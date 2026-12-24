package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"qzt-go-server/internal/app"
	"qzt-go-server/internal/model"
	appr "qzt-go-server/internal/model/approval"
	oa "qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/pkg/datascope"
	"qzt-go-server/pkg/xtime"
)

func TestExpenseSubmissionMaterials(t *testing.T) {
	office := oa.OaExpense{ExpenseType: oa.ExpenseTypeOffice, Amount: decimal.RequireFromString("24.30")}
	items := []oa.OaExpenseItem{{ItemType: "文具", InvoiceNo: "INV-01", Amount: office.Amount}}
	kinds := map[string]bool{"INVOICE": true}
	if err := validateExpenseSubmission(office, items, kinds); err != nil {
		t.Fatal(err)
	}
	for _, missing := range []map[string]bool{
		{},
		{"PURCHASE_APPROVAL": true, "SALES_LIST": true},
		{"VOUCHER": true},
	} {
		if validateExpenseSubmission(office, items, missing) == nil {
			t.Fatalf("accepted office expense without invoice: %v", missing)
		}
	}
	items[0].InvoiceNo = " "
	if validateExpenseSubmission(office, items, kinds) == nil {
		t.Fatal("accepted office expense without invoice number")
	}
	items[0].InvoiceNo = ""
	for _, code := range []string{oa.ExpenseTypeTravel, "HOSPITALITY", "OTHER", "MEAL", "TRAINING", "COURIER", "PARKING_TOLL", "CUSTOM"} {
		office.ExpenseType = code
		if validateExpenseSubmission(office, items, map[string]bool{"SALES_LIST": true}) == nil {
			t.Fatalf("%s accepted unrelated evidence", code)
		}
		for _, kind := range []string{"INVOICE", "VOUCHER"} {
			if err := validateExpenseSubmission(office, items, map[string]bool{kind: true}); err != nil {
				t.Fatalf("%s %s: %v", code, kind, err)
			}
		}
	}
	office.ExpenseType = oa.ExpenseTypeCommunication
	items[0].InvoiceNo = " "
	if validateExpenseSubmission(office, items, kinds) == nil {
		t.Fatal("accepted missing invoice number")
	}
	office.ExpenseType = oa.ExpenseTypeTransport
	if err := validateExpenseSubmission(office, items, map[string]bool{"VOUCHER": true}); err != nil {
		t.Fatal(err)
	}
	items[0].Amount = decimal.RequireFromString("14")
	if validateExpenseSubmission(office, items, kinds) == nil {
		t.Fatal("accepted inconsistent legacy total")
	}
	for _, v := range []string{"24.301", "24.31", "24.29", "-0.01", "0"} {
		if _, err := checkedExpenseItems(office.Amount, []ExpenseItemInput{{Amount: v}}); err == nil {
			t.Fatalf("accepted invalid amount %s", v)
		}
	}
}

func TestExpenseOwnershipSubmissionAndPayment(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	prev := app.DB
	app.DB = db
	t.Cleanup(func() { app.DB = prev; sqlDB.Close() })
	if err := db.AutoMigrate(&model.SysDict{}, &model.SysDictItem{}, &model.SysUser{}, &oa.OaExpense{}, &oa.OaExpenseItem{}, &oa.OaExpensePayment{},
		&appr.ApprovalInstance{}, &appr.ApprovalTask{}, &model.SysAttachment{}, &expenseSubmission{}, &receivingAccountRow{}, &appr.ApprovalNode{}); err != nil {
		t.Fatal(err)
	}
	dict := model.SysDict{Code: "EXPENSE_TYPE", Name: "费用类型", Status: 1, Items: []model.SysDictItem{
		{Value: "COMMUNICATION", Label: "通讯"}, {Value: "CUSTOM", Label: "自定义"},
	}}
	if err := db.Create(&dict).Error; err != nil {
		t.Fatal(err)
	}
	if err := validateExpenseType(context.Background(), "CUSTOM"); err != nil {
		t.Fatal(err)
	}
	if validateExpenseType(context.Background(), "UNKNOWN") == nil {
		t.Fatal("accepted unknown expense type")
	}
	cashier := model.SysRole{Code: "oa_cashier", Name: "出纳", Status: 1}
	if err := db.Create(&cashier).Error; err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"applicant", "unrelated", "cashier", "approver"} {
		user := model.SysUser{Username: name, Status: 1}
		if name == "cashier" {
			user.Roles = []model.SysRole{cashier}
		}
		if err := db.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
	}
	row := oa.OaExpense{ExpenseNo: "EXP-01", ApplicantID: 1, ApprovalStatus: "NONE", Title: "通讯费", ExpenseType: "COMMUNICATION", OccurDate: xtime.Now(), Amount: decimal.NewFromInt(30)}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&oa.OaExpenseItem{ExpenseID: row.ID, ItemType: "电话费", Amount: row.Amount, InvoiceNo: "A120"}).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc := NewExpenseService()
	identity := func(id uint) context.Context { return context.WithValue(ctx, datascope.CtxUserIDKey, id) }
	if err := ValidateExpenseSubmission(ctx, row.ID, 1); err == nil || err.Error() != "请编辑报销单，补全收款人姓名、所属银行、开户行和银行卡号" {
		t.Fatal("expected missing account", err)
	}
	if err := SaveMyReceivingAccount(ctx, 1, &oa.ReceivingAccount{AccountName: "演示", Bank: "测试支行", AccountNo: "0099 8877"}); err == nil {
		t.Fatal("expected missing bank name")
	}
	account := oa.ReceivingAccount{AccountName: "演示", BankName: "测试银行", Bank: "测试支行", AccountNo: "0099 8877"}
	if err := SaveMyReceivingAccount(ctx, 1, &account); err != nil {
		t.Fatal(err)
	}
	account.AccountNo = "0012 3456"
	update := UpdateExpenseRequest{Title: row.Title, Items: []ExpenseItemInput{{ItemType: "电话费", Amount: "30", InvoiceNo: "A120"}}, ReceivingAccount: &account}
	if err := svc.Update(identity(1), row.ID, &update); err != nil {
		t.Fatal(err)
	}
	if a, err := MyReceivingAccount(ctx, 1); err != nil || a == nil || a.BankName != "测试银行" || a.AccountNo != "00998877" {
		t.Fatal("default unexpectedly changed", err)
	}
	if a, err := MyReceivingAccount(ctx, 2); err != nil || a != nil {
		t.Fatal("shared profile", err)
	}
	if a, err := svc.GetByID(identity(1), row.ID); err != nil || a.ReceivingAccount == nil || a.ReceivingAccount.AccountNo != "00123456" {
		t.Fatal("draft override missing", err)
	}
	if err := ValidateExpenseSubmission(ctx, row.ID, 1); err == nil {
		t.Fatal("accepted missing evidence")
	}
	if err := db.Create(&model.SysAttachment{BizType: "EXPENSE", ResourceID: row.ID, Kind: "INVOICE", FileName: "invoice.pdf", ObjectKey: "private-invoice", Visibility: "private", Size: 100, UploaderID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := ValidateExpenseSubmission(ctx, row.ID, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.SysDictItem{}).Where("dict_id = ? AND value = ?", dict.ID, row.ExpenseType).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if ValidateExpenseSubmission(ctx, row.ID, 1) == nil {
		t.Fatal("accepted disabled expense type")
	}
	if err := db.Model(&model.SysDictItem{}).Where("dict_id = ? AND value = ?", dict.ID, row.ExpenseType).Update("status", 1).Error; err != nil {
		t.Fatal(err)
	}
	if err := ValidateExpenseSubmission(ctx, row.ID, 2); err == nil {
		t.Fatal("allowed another user to submit")
	}
	if err := svc.Delete(identity(2), row.ID); err == nil {
		t.Fatal("allowed another user to delete")
	}
	if _, err := svc.GetByID(identity(2), row.ID); err == nil {
		t.Fatal("allowed another user to read")
	}
	if err := db.Model(&row).Update("approval_status", "APPROVING").Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.Update(identity(1), row.ID, &UpdateExpenseRequest{Title: "changed"}); err == nil {
		t.Fatal("edited an in-flight expense")
	}
	instance := appr.ApprovalInstance{Type: "EXPENSE", ResourceID: row.ID, SubmitterID: 1, ApprovalStatus: "APPROVING"}
	if err := db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&appr.ApprovalTask{InstanceID: instance.ID, ApproverID: 4}).Error; err != nil {
		t.Fatal(err)
	}
	if err := BindExpenseApproval(ctx, row.ID, instance.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Where("resource_id = ?", row.ID).Delete(&model.SysAttachment{}).Error; err != nil {
		t.Fatal(err)
	}
	snapshot, err := ReadExpenseSnapshot(ctx, instance.ID)
	if err != nil || len(snapshot.Items) != 1 || len(snapshot.Evidence) != 1 || snapshot.Evidence[0].ObjectKey != "private-invoice" {
		t.Fatalf("lost historical submission %v %v", snapshot, err)
	}
	account.AccountNo = "11111111"
	if err := SaveMyReceivingAccount(ctx, 1, &account); err != nil {
		t.Fatal(err)
	}
	if a, err := ExpenseSubmissionForUser(ctx, row.ID, instance.ID, 1); err != nil || a.ReceivingAccount.AccountNo != "00123456" {
		t.Fatal("snapshot changed", err)
	}
	if a, err := ExpenseSubmissionForUser(ctx, row.ID, instance.ID, 4); err != nil || a.ReceivingAccount.AccountNo != "**** 3456" || !a.ReceivingAccount.IsMasked {
		t.Fatal("reviewer account leak", err)
	}
	node := appr.ApprovalNode{Name: "财务复核", FlowVersionID: instance.FlowVersionID, NodeType: "APPROVER"}
	if err := db.Create(&node).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&appr.ApprovalTask{}).Where("instance_id = ?", instance.ID).Update("node_id", node.ID).Error; err != nil {
		t.Fatal(err)
	}
	if a, err := ExpenseSubmissionForUser(ctx, row.ID, instance.ID, 4); err != nil || a.ReceivingAccount.AccountNo != "00123456" {
		t.Fatal("finance account missing", err)
	}
	if _, err := ExpenseSubmissionForUser(ctx, row.ID, instance.ID, 2); err == nil {
		t.Fatal("unrelated user read archived approval")
	}
	if _, err := ExpenseSubmissionForUser(ctx, row.ID+1, instance.ID, 1); err == nil {
		t.Fatal("read archived evidence through a different expense")
	}
	if _, err := svc.GetByID(identity(4), row.ID); err != nil {
		t.Fatal(err)
	}
	if _, n, err := svc.List(identity(2), 1, 10, 0, "", "", "", "", -1); err != nil || n != 0 {
		t.Fatalf("unexpected unrelated list %d %v", n, err)
	}
	payment := ExpensePaymentRequest{PaymentDate: time.Now().Format(time.DateOnly)}
	if err := svc.MarkPaid(ctx, row.ID, 3, payment); err == nil {
		t.Fatal("paid before approval")
	}
	if err := db.Model(&row).Update("approval_status", "APPROVED").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&instance).Update("approval_status", "APPROVED").Error; err != nil {
		t.Fatal(err)
	}
	if a, err := svc.GetByID(identity(3), row.ID); err != nil || a.ReceivingAccount == nil || a.ReceivingAccount.AccountNo != "00123456" {
		t.Fatal("cashier did not receive submitted account", err)
	}
	if err := svc.MarkPaid(ctx, row.ID, 1, payment); err == nil {
		t.Fatal("applicant marked paid")
	}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := svc.MarkPaid(ctx, row.ID, 3, payment); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if _, n, err := svc.List(identity(3), 1, 10, 0, "", "", "", "APPROVED", 1); err != nil || n != 1 {
		t.Fatalf("cashier list %d %v", n, err)
	}
	detail, err := svc.GetByID(identity(1), row.ID)
	if err != nil || detail.Payment == nil || detail.Expense.PaymentStatus != 1 || detail.Payment.VoucherNo != "" || detail.Payment.CashierID != 3 {
		t.Fatalf("invalid payment %+v %v", detail, err)
	}
	payment.VoucherNo = "P-02"
	if err := svc.MarkPaid(ctx, row.ID, 3, payment); err == nil {
		t.Fatal("replaced an existing payment")
	}
	if err := db.Model(&cashier).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if yes, err := IsOACashier(ctx, 3); err != nil || yes {
		t.Fatalf("disabled role granted access: %v %v", yes, err)
	}
}

func TestExpenseApplicantName(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	prev := app.DB
	app.DB = db
	t.Cleanup(func() { app.DB = prev; sqlDB.Close() })
	if err := db.AutoMigrate(&model.SysRole{}, &model.SysUser{}, &oa.OaExpense{}, &oa.OaExpenseItem{}, &oa.OaExpensePayment{},
		&appr.ApprovalInstance{}, &appr.ApprovalTask{}, &receivingAccountRow{}); err != nil {
		t.Fatal(err)
	}
	cashierRole := model.SysRole{Code: "oa_cashier", Name: "出纳", Status: 1}
	if err := db.Create(&cashierRole).Error; err != nil {
		t.Fatal(err)
	}
	alice := model.SysUser{Username: "alice", Nickname: "张三", Status: 1}
	bob := model.SysUser{Username: "bob", Nickname: "", Status: 0}
	cashier := model.SysUser{Username: "cashier", Nickname: "出纳", Status: 1, Roles: []model.SysRole{cashierRole}}
	for _, u := range []*model.SysUser{&alice, &bob, &cashier} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Soft-delete alice to verify archived/departed users still resolve to nickname.
	if err := db.Delete(&alice).Error; err != nil {
		t.Fatal(err)
	}
	e1 := oa.OaExpense{ExpenseNo: "EXP-101", ApplicantID: alice.ID, ApprovalStatus: oa.ApprovalStatusApproved, Title: "差旅", ExpenseType: oa.ExpenseTypeTravel, Amount: decimal.NewFromInt(100)}
	e2 := oa.OaExpense{ExpenseNo: "EXP-102", ApplicantID: bob.ID, ApprovalStatus: oa.ApprovalStatusApproved, Title: "办公", ExpenseType: oa.ExpenseTypeOffice, Amount: decimal.NewFromInt(50)}
	if err := db.Create(&e1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&e2).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewExpenseService()
	ctx := context.WithValue(context.Background(), datascope.CtxUserIDKey, cashier.ID)
	list, total, err := svc.List(ctx, 1, 10, 0, "", "", "", "", -1)
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("unexpected list: total=%d len=%d err=%v", total, len(list), err)
	}
	got := map[uint]string{}
	for _, item := range list {
		got[item.ID] = item.ApplicantName
	}
	if got[e1.ID] != "张三" || got[e2.ID] != "bob" {
		t.Fatalf("unexpected applicant names in list: %+v", got)
	}
	detail, err := svc.GetByID(ctx, e1.ID)
	if err != nil || detail.Expense.ApplicantName != "张三" {
		t.Fatalf("unexpected detail applicant_name: %+v err=%v", detail, err)
	}
}
