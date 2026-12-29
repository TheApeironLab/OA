package service

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"qzt-go-server/internal/app"
	"qzt-go-server/internal/model"
	apprmodel "qzt-go-server/internal/model/approval"
	oa "qzt-go-server/internal/model/oa"
	oasvc "qzt-go-server/internal/module/oa/service"
	"qzt-go-server/pkg/xtime"
)

func TestExpenseCashierNodeApprovalRecordsPayment(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	prev := app.DB
	app.DB = db
	t.Cleanup(func() { app.DB = prev; _ = sqlDB.Close() })

	if err := db.AutoMigrate(
		&model.SysUser{},
		&model.SysRole{},
		&model.SysDict{},
		&model.SysDictItem{},
		&model.SysAttachment{},
		&oa.OaExpense{},
		&oa.OaExpenseItem{},
		&oa.OaExpensePayment{},
		&oa.OaMessage{},
		&apprmodel.ApprovalFlow{},
		&apprmodel.ApprovalFlowVersion{},
		&apprmodel.ApprovalNode{},
		&apprmodel.ApprovalNodeApprover{},
		&apprmodel.ApprovalNodeLink{},
		&apprmodel.ApprovalInstance{},
		&apprmodel.ApprovalTask{},
		&apprmodel.ApprovalRecord{},
		&apprmodel.ApprovalAddSignTask{},
	); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE oa_expense_submission (instance_id INTEGER PRIMARY KEY, expense_id INTEGER, document TEXT)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE oa_receiving_account (scope_type TEXT, subject_id INTEGER, account_name TEXT, bank_name TEXT, bank TEXT, account_no TEXT, updated_at DATETIME, PRIMARY KEY (scope_type, subject_id))`).Error; err != nil {
		t.Fatal(err)
	}

	dict := model.SysDict{Code: "EXPENSE_TYPE", Name: "费用类型", Status: 1, Items: []model.SysDictItem{{Value: "COMMUNICATION", Label: "通讯", Status: 1}}}
	if err := db.Create(&dict).Error; err != nil {
		t.Fatal(err)
	}
	applicant := model.SysUser{Username: "emp", Nickname: "报销人", Status: 1}
	finance := model.SysUser{Username: "fin", Nickname: "出纳兼财务", Status: 1}
	for _, u := range []*model.SysUser{&applicant, &finance} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}

	// Build flow: 开始 -> 财务复核(finance) -> 出纳打款(finance) -> 结束
	flow := apprmodel.ApprovalFlow{Number: "EXP-FLOW", Name: "报销审批", FormType: apprmodel.FormTypeExpense, Enable: 1}
	if err := db.Create(&flow).Error; err != nil {
		t.Fatal(err)
	}
	ver := apprmodel.ApprovalFlowVersion{FlowID: flow.ID}
	if err := db.Create(&ver).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&flow).Update("current_version_id", ver.ID).Error; err != nil {
		t.Fatal(err)
	}
	nStart := apprmodel.ApprovalNode{FlowVersionID: ver.ID, Number: "start", Name: "开始", NodeType: apprmodel.NodeTypeStart, ExecuteTiming: apprmodel.TimingCreate, Sort: 0}
	nReview := apprmodel.ApprovalNode{FlowVersionID: ver.ID, Number: "review", Name: "财务复核", NodeType: apprmodel.NodeTypeApprover, Sort: 1}
	nCashier := apprmodel.ApprovalNode{FlowVersionID: ver.ID, Number: "cashier", Name: "出纳打款", NodeType: apprmodel.NodeTypeApprover, Sort: 2}
	nEnd := apprmodel.ApprovalNode{FlowVersionID: ver.ID, Number: "end", Name: "结束", NodeType: apprmodel.NodeTypeEnd, Sort: 3}
	for _, n := range []*apprmodel.ApprovalNode{&nStart, &nReview, &nCashier, &nEnd} {
		if err := db.Create(n).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, nID := range []uint{nReview.ID, nCashier.ID} {
		cfg := apprmodel.ApprovalNodeApprover{
			ID:                  nID,
			FlowVersionID:       ver.ID,
			ApprovalType:        "MANUAL",
			ApproverType:        apprmodel.ApproverTypeMember,
			ApproverList:        "[2]",
			MultiApproverMode:   apprmodel.MultiModeAll,
			EmptyApproverAction: "REJECT",
			SameSubmitterAction: apprmodel.SameSubmitterAllow,
		}
		if err := db.Create(&cfg).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, l := range []apprmodel.ApprovalNodeLink{
		{FlowVersionID: ver.ID, FromNodeID: nStart.ID, ToNodeID: nReview.ID},
		{FlowVersionID: ver.ID, FromNodeID: nReview.ID, ToNodeID: nCashier.ID},
		{FlowVersionID: ver.ID, FromNodeID: nCashier.ID, ToNodeID: nEnd.ID},
	} {
		if err := db.Create(&l).Error; err != nil {
			t.Fatal(err)
		}
	}

	exp := oa.OaExpense{
		ExpenseNo:      "BX-CASHIER-01",
		Title:          "通讯费报销",
		ApplicantID:    applicant.ID,
		ExpenseType:    "COMMUNICATION",
		Amount:         decimal.NewFromInt(88),
		OccurDate:      xtime.Now(),
		ApprovalStatus: oa.ApprovalStatusNone,
	}
	if err := db.Create(&exp).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&oa.OaExpenseItem{ExpenseID: exp.ID, ItemType: "话费", Amount: exp.Amount, InvoiceNo: "INV-88"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.SysAttachment{BizType: "EXPENSE", Kind: "INVOICE", ResourceID: exp.ID, UploaderID: applicant.ID, Visibility: "private", Size: 12, FileName: "inv.pdf", ObjectKey: "inv-key", URL: "inv-key"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO oa_receiving_account VALUES ('EXPENSE', ?, '报销人', '招商银行', '科技园支行', '6225880100001234', CURRENT_TIMESTAMP)`, exp.ID).Error; err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	apprSvc := NewApprovalService()
	todoSvc := NewTodoService()

	inst, err := apprSvc.Push(ctx, &PushRequest{FormType: apprmodel.FormTypeExpense, ResourceID: exp.ID}, applicant.ID)
	if err != nil {
		t.Fatalf("push failed: %v", err)
	}

	// Step 1: 财务复核 should NOT require expense payment fields.
	todos, total, err := todoSvc.ListTodo(ctx, 1, 10, finance.ID)
	if err != nil || total != 1 || todos[0].NodeName != "财务复核" || todos[0].RequireExpensePayment {
		t.Fatalf("unexpected step 1 todo: %+v err=%v", todos, err)
	}
	if todos[0].Instance == nil || todos[0].Instance.SubmitterName != applicant.Nickname {
		t.Fatal("pending task missing applicant nickname")
	}
	if err := apprSvc.Approve(ctx, &ApproveRequest{TaskID: todos[0].ID, Comment: "核对无误"}, finance.ID); err != nil {
		t.Fatalf("step 1 approve failed: %v", err)
	}

	// Step 2: 出纳打款 requires payment_date, and can see unmasked account during APPROVING.
	todos, total, err = todoSvc.ListTodo(ctx, 1, 10, finance.ID)
	if err != nil || total != 1 || todos[0].NodeName != "出纳打款" || !todos[0].RequireExpensePayment {
		t.Fatalf("unexpected step 2 todo: %+v err=%v", todos, err)
	}
	snap, err := oasvc.ExpenseSubmissionForUser(ctx, exp.ID, inst.ID, finance.ID)
	if err != nil || snap.ReceivingAccount == nil || snap.ReceivingAccount.IsMasked || snap.ReceivingAccount.AccountNo != "6225880100001234" {
		t.Fatalf("cashier node should see unmasked account during APPROVING: %+v err=%v", snap, err)
	}
	if err := apprSvc.Approve(ctx, &ApproveRequest{TaskID: todos[0].ID}, finance.ID); err == nil {
		t.Fatal("approved cashier payout node without payment_date")
	}
	if err := apprSvc.Approve(ctx, &ApproveRequest{
		TaskID:      todos[0].ID,
		PaymentDate: "2026-12-18",
		VoucherNo:   "PZ-202612-001",
		Comment:     "网银已转",
	}, finance.ID); err != nil {
		t.Fatalf("cashier payout approve failed: %v", err)
	}

	var updatedExp oa.OaExpense
	if err := db.First(&updatedExp, exp.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updatedExp.ApprovalStatus != oa.ApprovalStatusApproved || updatedExp.PaymentStatus != oa.PaymentStatusPaid {
		t.Fatalf("expected APPROVED + Paid, got %+v", updatedExp)
	}
	var payment oa.OaExpensePayment
	if err := db.First(&payment, "expense_id = ?", exp.ID).Error; err != nil {
		t.Fatalf("missing oa_expense_payment row: %v", err)
	}
	if payment.CashierID != finance.ID || payment.VoucherNo != "PZ-202612-001" || payment.PaymentDate.Time().Format(time.DateOnly) != "2026-12-18" {
		t.Fatalf("unexpected payment row: %+v", payment)
	}
	var records []apprmodel.ApprovalRecord
	if err := db.Where("instance_id = ?", inst.ID).Order("id ASC").Find(&records).Error; err != nil || len(records) != 2 {
		t.Fatalf("unexpected records: %+v err=%v", records, err)
	}
	if records[1].Comment != "网银已转；已付款（付款日期：2026-12-18，记账凭证：PZ-202612-001）" {
		t.Fatalf("unexpected cashier record comment: %q", records[1].Comment)
	}
	if err := db.Model(&applicant).Updates(map[string]any{"nickname": "", "status": 0}).Error; err != nil {
		t.Fatal(err)
	}
	processed, _, err := todoSvc.ListProcessed(ctx, 1, 10, finance.ID)
	if err != nil || len(processed) != 2 {
		t.Fatalf("unexpected processed tasks: %v, %v", len(processed), err)
	}
	for _, task := range processed {
		if task.Instance == nil || task.Instance.SubmitterName != applicant.Username {
			t.Fatal("processed task missing disabled applicant's username")
		}
	}
}
