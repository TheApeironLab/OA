package service

import (
	"context"
	dbmysql "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"gorm.io/driver/mysql"
	"os"
	"path/filepath"
	"qzt-go-server/internal/repository"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"qzt-go-server/internal/app"
	"qzt-go-server/internal/model"
	oa "qzt-go-server/internal/model/oa"
)

func paymentTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("QZT_PAYMENT_TEST_MYSQL")
	var db *gorm.DB
	var err error
	if dsn == "" {
		db, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	} else {
		cfg, parseErr := dbmysql.ParseDSN(dsn)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		if !strings.HasPrefix(cfg.Addr, "127.0.0.1:") {
			t.Fatal("payment integration tests require a loopback MySQL server")
		}
		cfg.DBName = ""
		admin, openErr := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{})
		if openErr != nil {
			t.Fatal(openErr)
		}
		name := "oa_payment_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if err := admin.Exec("CREATE DATABASE " + name + " CHARACTER SET utf8mb4").Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = admin.Exec("DROP DATABASE " + name).Error; conn, _ := admin.DB(); _ = conn.Close() })
		cfg.DBName = name
		cfg.MultiStatements = true
		db, err = gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{})
	}
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if dsn == "" {
		sqlDB.SetMaxOpenConns(1)
	} else {
		sqlDB.SetMaxOpenConns(8)
	}
	old := app.DB
	app.DB = db
	t.Cleanup(func() { app.DB = old; _ = sqlDB.Close() })
	if dsn == "" {
		if err := db.AutoMigrate(&oa.PaymentRequest{}, &oa.PaymentSubmission{}); err != nil {
			t.Fatal(err)
		}
	} else {
		migration, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "deploy", "apeiron", "migrations", "payment.sql"))
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if err := db.Exec(string(migration)).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := db.AutoMigrate(&model.SysAttachment{}, &model.SysDict{}, &model.SysDictItem{}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"INSERT INTO sys_dict (id,code,name,status) VALUES (1,'OA_PAYMENT_CATEGORY','请款类别',1)",
		"INSERT INTO sys_dict_item (dict_id,label,value,status) VALUES (1,'商品采购','GOODS',1),(1,'技术服务','TECH_SERVICE',1),(1,'工资','SALARY',1),(1,'停用','DISABLED',0)",
		"CREATE TABLE sys_role (id INTEGER PRIMARY KEY, code TEXT, status INTEGER, deleted_at TIMESTAMP)",
		"CREATE TABLE sys_user (id INTEGER PRIMARY KEY, status INTEGER, deleted_at TIMESTAMP, nickname TEXT, username TEXT, dept_id INTEGER)",
		"CREATE TABLE sys_user_role (sys_role_id INTEGER,sys_user_id INTEGER)",
		"CREATE TABLE approval_instance (id INTEGER PRIMARY KEY, type TEXT, resource_id INTEGER, deleted_at TIMESTAMP)",
		"CREATE TABLE approval_task (id INTEGER PRIMARY KEY, instance_id INTEGER, approver_id INTEGER, delegator_id INTEGER, deleted_at TIMESTAMP, node_id INTEGER, status TEXT)",
		"CREATE TABLE hrm_department (id INTEGER PRIMARY KEY, name TEXT, deleted_at TIMESTAMP)",
		"CREATE TABLE approval_node (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE approval_record (id INTEGER PRIMARY KEY, instance_id INTEGER, task_id INTEGER, result TEXT, comment TEXT, created_at DATETIME, deleted_at TIMESTAMP)",
		"INSERT INTO sys_user (id,status,nickname,dept_id) VALUES (12,1,'出纳',NULL),(11,1,'申请人',1),(51,1,'复核人',NULL)",
		"INSERT INTO hrm_department VALUES (1,'测试部',NULL)",
		"INSERT INTO approval_node VALUES (1,'财务复核')",
		"INSERT INTO sys_role VALUES (1,'oa_cashier',1,NULL)",
		"INSERT INTO sys_user_role VALUES (1,12)",
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestPaymentApprovalAndExceptions(t *testing.T) {
	db := paymentTestDB(t)
	ctx := context.Background()
	const owner, cashier, stranger = uint(11), uint(12), uint(99)
	svc := NewPaymentService()
	input := PaymentInput{Category: "TECH_SERVICE", OrdinaryNonRelated: true, Beneficiary: "测试单位", Bank: "测试银行", AccountNo: "111122223333", Amount: "10.01", Purpose: "测试服务", Basis: "TEST-SERVICE"}
	row, err := svc.Create(ctx, owner, input)
	if err != nil {
		t.Fatal(err)
	}
	submit := func(rowID, user uint, ft string, approved bool) error {
		return repository.Transaction(ctx, func(ctx context.Context) error {
			tx := repository.DBFrom(ctx)
			if err := ValidatePaymentSubmission(tx, ft, rowID, user); err != nil {
				return err
			}
			if err := BindPaymentSubmission(ctx, rowID, rowID+100); err != nil {
				return err
			}
			state := "APPROVING"
			if approved {
				state = "APPROVED"
			}
			return tx.Model(&oa.PaymentRequest{}).Where("id=?", rowID).Update("approval_status", state).Error
		})
	}
	evidence := func(id, user uint) {
		t.Helper()
		if err := db.Create(&model.SysAttachment{BizType: "PAYMENT", Kind: "VOUCHER", ResourceID: id, UploaderID: user, Visibility: "private", Size: 24, FileName: "test.pdf", ObjectKey: "test-key", URL: "test-key"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := submit(row.ID, owner, "PAYMENT", true); err == nil {
		t.Fatal("submitted without evidence")
	}
	if ok, err := CanViewPayment(ctx, row.ID, stranger); err != nil || ok {
		t.Fatalf("private draft visibility: %v %v", ok, err)
	}
	evidence(row.ID, owner)
	for _, category := range []string{"DISABLED", "UNKNOWN"} {
		if err := svc.Update(ctx, row.ID, owner, PaymentInput{Category: category}); err == nil {
			t.Fatalf("accepted invalid category %s", category)
		}
	}
	if err := submit(row.ID, stranger, "PAYMENT", true); err == nil {
		t.Fatal("stranger submitted draft")
	}
	if err := submit(row.ID, owner, "PAYMENT_RETRY", true); err == nil {
		t.Fatal("ordinary payment used shorter retry route")
	}
	if err := submit(row.ID, owner, "PAYMENT", true); err != nil {
		t.Fatal(err)
	}
	var snapshot oa.PaymentSubmission
	if err := db.Where("request_id=?", row.ID).First(&snapshot).Error; err != nil || snapshot.Terms.CategoryLabel != "技术服务" {
		t.Fatalf("category snapshot: %q, %v", snapshot.Terms.CategoryLabel, err)
	}
	if err := svc.Update(ctx, row.ID, owner, input); err == nil {
		t.Fatal("edited approved payment")
	}
	receipt := PaymentReceipt{Date: "2026-01-01"}
	if err := svc.MarkPaid(ctx, row.ID, cashier, PaymentReceipt{}); err == nil {
		t.Fatal("registered payment without a date")
	}
	if err := svc.MarkPaid(ctx, row.ID, cashier, PaymentReceipt{Date: receipt.Date, ReceiptNo: strings.Repeat("字", 101)}); err == nil {
		t.Fatal("accepted an oversized receipt number")
	}
	if err := svc.MarkPaid(ctx, row.ID, stranger, receipt); err == nil {
		t.Fatal("non-cashier registered payment")
	}
	if got, err := svc.List(ctx, cashier, 1, 10, "cashier"); err != nil || got.Total != 1 || len(got.List) != 1 || got.List[0].AccountNo != "" || got.List[0].ApplicantName != "申请人" {
		t.Fatalf("cashier queue exposes the wrong fields or count: %#v %v", got, err)
	}
	errs := make(chan error, 6)
	for i := 0; i < cap(errs); i++ {
		go func() { errs <- svc.MarkPaid(ctx, row.ID, cashier, receipt) }()
	}
	for i := 0; i < cap(errs); i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}

	if err := svc.MarkPaid(ctx, row.ID, cashier, PaymentReceipt{Date: receipt.Date, ReceiptNo: "OTHER"}); err == nil {
		t.Fatal("replaced existing receipt")
	}
	ret := PaymentReturn{Kind: paymentAccountChange, Date: "2026-01-02", Reason: "收款账号错误"}
	child, err := svc.Return(ctx, row.ID, cashier, ret)
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.Return(ctx, row.ID, cashier, ret)
	if err != nil || again.ID != child.ID {
		t.Fatalf("duplicate return: %#v %v", again, err)
	}
	if err := svc.MarkPaid(ctx, row.ID, cashier, receipt); err == nil {
		t.Fatal("paid a returned parent")
	}
	if original, err := GetPaymentSubmission(ctx, row.ID, row.ID+100, owner); err != nil || !original.IsHistorical {
		t.Fatalf("returned payment is not historical: %v", err)
	}
	evidence(child.ID, owner)
	if err := submit(child.ID, owner, "PAYMENT", true); err == nil {
		t.Fatal("re-approved uncorrected beneficiary")
	}
	updated := input
	updated.AccountNo = "444455556666"
	updated.Amount = "999.99"
	if err := svc.Update(ctx, child.ID, owner, updated); err == nil {
		t.Fatal("changed amount together with beneficiary")
	}
	updated.Amount = input.Amount
	if err := svc.Update(ctx, child.ID, owner, updated); err != nil {
		t.Fatal(err)
	}
	if err := submit(child.ID, owner, "PAYMENT", true); err != nil {
		t.Fatal(err)
	}
	check, err := svc.Get(ctx, child.ID, cashier)
	if err != nil || len(check.Submissions) != 1 {
		t.Fatalf("cashier detail: %v %v", check, err)
	}
	instance, err := GetPaymentSubmission(ctx, child.ID, child.ID+100, cashier)
	if err != nil || instance.IsHistorical || instance.ExceptionData == nil {
		t.Fatalf("missing linked instance snapshot: %+v %v", instance, err)
	}
	if _, err := GetPaymentSubmission(ctx, row.ID, child.ID+100, cashier); err == nil {
		t.Fatal("returned snapshot for wrong instance")
	}
	terms := check.Submissions[0].Terms
	if terms.Amount != "10.01" || terms.AccountNo != updated.AccountNo {
		t.Fatalf("wrong change snapshot: %+v", terms)
	}
	// A reviewer of the correction can see the source, but an unrelated user cannot.
	if err = db.Exec("INSERT INTO approval_instance VALUES (1,'PAYMENT',?,NULL)", child.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("INSERT INTO approval_task (id,instance_id,approver_id) VALUES (1,1,14)").Error; err != nil {
		t.Fatal(err)
	}
	if ok, err := CanViewPayment(ctx, row.ID, 14); err != nil || !ok {
		t.Fatalf("reviewer has no parent: %v %v", ok, err)
	}
	if ok, err := CanViewPayment(ctx, row.ID, stranger); err != nil || ok {
		t.Fatalf("parent leaked: %v %v", ok, err)
	}
	ret = PaymentReturn{Kind: paymentBankRetry, Date: "2026-01-04", Reason: "网银制单错误"}
	retry, err := svc.Return(ctx, child.ID, cashier, ret)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Update(ctx, retry.ID, cashier, input); err == nil {
		t.Fatal("changed retry terms")
	}
	evidence(retry.ID, cashier)
	if err := submit(retry.ID, owner, "PAYMENT_RETRY", true); err == nil {
		t.Fatal("applicant submitted cashier retry")
	}
	if err := submit(retry.ID, cashier, "PAYMENT_RETRY", true); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.List(ctx, owner, 1, 10, "mine"); err != nil || len(got.List) != 3 ||
		got.List[0].ApplicantName != "出纳" || got.List[1].ApplicantName != "申请人" || got.List[2].ApplicantName != "申请人" {
		t.Fatalf("wrong applicant names for retry and original requests: %v", err)
	}
	if err := svc.MarkPaid(ctx, retry.ID, cashier, PaymentReceipt{Date: "2026-01-05", ReceiptNo: "TEST-R2"}); err != nil {
		t.Fatal(err)
	}
	if paid, err := svc.Get(ctx, retry.ID, cashier); err != nil || paid.ReceiptNo != "TEST-R2" {
		t.Fatalf("legacy receipt number was not preserved: %v", err)
	}
}

func TestPaymentRejectsUnsupportedAmounts(t *testing.T) {
	for _, amount := range []string{"1.001", "-1", "1e6", "9999999999999"} {
		if _, err := normalizePayment(PaymentInput{Amount: amount}); err == nil {
			t.Fatalf("accepted %q", amount)
		}
	}
	db := paymentTestDB(t)
	svc := NewPaymentService()
	ctx := context.Background()
	for _, input := range []PaymentInput{
		{Category: "SERVICE", OrdinaryNonRelated: true, Amount: "5000000.01"},
		{Category: "GOODS", OrdinaryNonRelated: false, Amount: "100"},
	} {
		input.Beneficiary, input.Bank, input.AccountNo, input.Purpose, input.Basis = "测试单位", "测试银行", "111122223333", "服务", "合同"
		row, err := svc.Create(ctx, 11, input)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.SysAttachment{BizType: "PAYMENT", Kind: "VOUCHER", ResourceID: row.ID, UploaderID: 11, Visibility: "private", Size: 8, ObjectKey: "test-key"}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Transaction(func(tx *gorm.DB) error { return ValidatePaymentSubmission(tx, "PAYMENT", row.ID, 11) }); err == nil {
			t.Fatal("accepted out-of-scope payment")
		}
	}
}

func TestPaymentReviewerReadsOnlyTheirVersion(t *testing.T) {
	db := paymentTestDB(t)
	ctx := context.Background()
	svc := NewPaymentService()
	input := PaymentInput{Category: "SERVICE", OrdinaryNonRelated: true, Beneficiary: "测试单位", Bank: "测试银行", AccountNo: "111122223333", Amount: "12.50", Purpose: "服务", Basis: "依据"}
	const owner, first, second = uint(11), uint(51), uint(52)
	row, err := svc.Create(ctx, owner, input)
	if err != nil {
		t.Fatal(err)
	}
	addFile := func(name string) uint {
		t.Helper()
		att := model.SysAttachment{BizType: "PAYMENT", Kind: "VOUCHER", ResourceID: row.ID, UploaderID: owner, Visibility: "private", Size: 10, FileName: name, ObjectKey: name}
		if err := db.Create(&att).Error; err != nil {
			t.Fatal(err)
		}
		return att.ID
	}
	bind := func(inst, reviewer uint) {
		t.Helper()
		if err := repository.Transaction(ctx, func(ctx context.Context) error {
			tx := repository.DBFrom(ctx)
			if err := ValidatePaymentSubmission(tx, "PAYMENT", row.ID, owner); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO approval_instance VALUES (?,'PAYMENT',?,NULL)", inst, row.ID).Error; err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO approval_task (id,instance_id,approver_id,node_id,status) VALUES (?,?,?,1,'APPROVING')", inst, inst, reviewer).Error; err != nil {
				return err
			}
			if err := BindPaymentSubmission(ctx, row.ID, inst); err != nil {
				return err
			}
			return tx.Model(row).Update("approval_status", "APPROVING").Error
		}); err != nil {
			t.Fatal(err)
		}
	}
	a := addFile("a.pdf")
	bind(1, first)
	detail, err := svc.Get(ctx, row.ID, first)
	if err != nil || detail.ApplicantName != "申请人" || detail.DepartmentName != "测试部" || len(detail.ApprovalSteps) != 1 || detail.ApprovalSteps[0].Approver != "复核人" || detail.ApprovalSteps[0].HandledAt != nil {
		t.Fatalf("pending progress: %+v %v", detail, err)
	}
	if err := db.Exec("INSERT INTO approval_record VALUES (1,1,1,'REJECT','第一轮意见',CURRENT_TIMESTAMP,NULL)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(row).Update("approval_status", "UNAPPROVED").Error; err != nil {
		t.Fatal(err)
	}
	input.AccountNo = "222233334444"
	if err := svc.Update(ctx, row.ID, owner, input); err != nil {
		t.Fatal(err)
	}
	b := addFile("b.pdf")
	if err := db.Delete(&model.SysAttachment{}, a).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, row.ID, first); err == nil {
		t.Fatal("old reviewer read revised draft")
	}
	if ok, err := CanViewPayment(ctx, row.ID, first); err != nil || ok {
		t.Fatalf("old reviewer can list draft evidence: %v %v", ok, err)
	}
	if key, err := PaymentSnapshotEvidence(ctx, row.ID, 1, a, first); err != nil || key != "a.pdf" {
		t.Fatalf("cannot sign retained evidence: %s %v", key, err)
	}
	if _, err := PaymentSnapshotEvidence(ctx, row.ID, 1, b, first); err == nil {
		t.Fatal("signed another version's evidence")
	}
	bind(2, second)
	if original, err := GetPaymentSubmission(ctx, row.ID, 1, first); err != nil || !original.IsHistorical {
		t.Fatalf("superseded payment is not historical: %v", err)
	}
	if _, err := svc.Get(ctx, row.ID, first); err == nil {
		t.Fatal("old reviewer read new submission")
	}
	if _, err := GetPaymentSubmission(ctx, row.ID, 2, first); err == nil {
		t.Fatal("old reviewer read new snapshot")
	}
	if _, err := GetPaymentSubmission(ctx, row.ID, 1, second); err == nil {
		t.Fatal("new reviewer read old snapshot")
	}
	newer, err := svc.Get(ctx, row.ID, second)
	if err != nil || len(newer.Submissions) != 1 {
		t.Fatalf("new reviewer history: %+v %v", newer, err)
	}
	if len(newer.ApprovalSteps) != 1 || newer.ApprovalSteps[0].InstanceID != 2 {
		t.Fatal("reviewer saw another submission's approval history")
	}
	if newer.Submissions[0].Terms.AccountNo != input.AccountNo {
		t.Fatal("new snapshot has wrong account")
	}
}

func TestPaymentDraftRequiredAndSalaryWorkflow(t *testing.T) {
	db := paymentTestDB(t)
	ctx := context.Background()
	svc := NewPaymentService()
	const owner, cashier = uint(11), uint(12)

	// Non-salary draft rejects missing required fields on Create.
	if _, err := svc.Create(ctx, owner, PaymentInput{Category: "GOODS", Amount: "100", Purpose: "采购", Basis: "合同"}); err == nil {
		t.Fatal("accepted non-salary draft without receiving account")
	}
	if _, err := svc.Create(ctx, owner, PaymentInput{Category: "SALARY", Amount: "0", Purpose: "12月工资", Basis: "工资表"}); err == nil {
		t.Fatal("accepted zero-amount salary draft")
	}

	// Salary draft allows omitted receiving account and unchecked OrdinaryNonRelated, and clears stale account fields.
	row, err := svc.Create(ctx, owner, PaymentInput{
		Category:           "SALARY",
		Amount:             "258000.50",
		Beneficiary:        "不应保留",
		Bank:               "不应保留",
		AccountNo:          "111122223333",
		Purpose:            "2026年12月全员工资",
		Basis:              "2026年12月工资明细表",
		OrdinaryNonRelated: true,
	})
	if err != nil {
		t.Fatalf("salary create failed: %v", err)
	}
	if row.Beneficiary != "" || row.Bank != "" || row.AccountNo != "" || row.OrdinaryNonRelated {
		t.Fatalf("salary draft retained account or scope fields: %+v", row)
	}
	if err := db.Create(&model.SysAttachment{BizType: "PAYMENT", Kind: "VOUCHER", ResourceID: row.ID, UploaderID: owner, Visibility: "private", Size: 32, FileName: "payroll.xlsx", ObjectKey: "payroll-key", URL: "payroll-key"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := ValidatePaymentSubmission(tx, "PAYMENT", row.ID, owner); err != nil {
			return err
		}
		return tx.Model(&oa.PaymentRequest{}).Where("id=?", row.ID).Update("approval_status", oa.ApprovalStatusApproved).Error
	}); err != nil {
		t.Fatalf("salary submit failed: %v", err)
	}
	var snapshot oa.PaymentSubmission
	if err := db.Where("request_id=?", row.ID).First(&snapshot).Error; err != nil || snapshot.Terms.CategoryLabel != "工资" || snapshot.Terms.Beneficiary != "" {
		t.Fatalf("unexpected salary snapshot: %+v %v", snapshot, err)
	}

	// Salary return rejects ACCOUNT_CHANGE, allows BANK_RETRY.
	if _, err := svc.Return(ctx, row.ID, cashier, PaymentReturn{Kind: paymentAccountChange, Date: "2026-12-18", Reason: "误选账户变更"}); err == nil {
		t.Fatal("accepted ACCOUNT_CHANGE for salary payment")
	}
	if _, err := svc.Return(ctx, row.ID, cashier, PaymentReturn{Kind: paymentBankRetry, Date: "2026-12-18", Reason: "网银代发失败"}); err != nil {
		t.Fatalf("salary BANK_RETRY failed: %v", err)
	}

	// Salary still enforces <= 5,000,000 limit on submission.
	over, err := svc.Create(ctx, owner, PaymentInput{Category: "SALARY", Amount: "5000000.01", Purpose: "超大额工资", Basis: "工资表"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.SysAttachment{BizType: "PAYMENT", Kind: "VOUCHER", ResourceID: over.ID, UploaderID: owner, Visibility: "private", Size: 16, FileName: "payroll2.xlsx", ObjectKey: "payroll-key-2", URL: "payroll-key-2"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return ValidatePaymentSubmission(tx, "PAYMENT", over.ID, owner) }); err == nil {
		t.Fatal("accepted salary payment over 5,000,000 limit")
	}
}
