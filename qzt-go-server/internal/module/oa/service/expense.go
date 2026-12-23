package service

import (
	"context"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"qzt-go-server/internal/model"
	"qzt-go-server/internal/pkg/datascope"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	oamodel "qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/pkg/numbergen"
	"qzt-go-server/internal/repository"
	oarepo "qzt-go-server/internal/repository/oa"
	"qzt-go-server/pkg/xtime"
)

// expense.go 报销单服务。

// ExpenseService 报销单服务。
type ExpenseService struct {
	repo     *oarepo.ExpenseRepo
	itemRepo *oarepo.ExpenseItemRepo
}

func NewExpenseService() *ExpenseService {
	return &ExpenseService{repo: oarepo.NewExpenseRepo(), itemRepo: oarepo.NewExpenseItemRepo()}
}

// CreateExpenseRequest 新建报销单。
type CreateExpenseRequest struct {
	ReceivingAccount *oamodel.ReceivingAccount `json:"receiving_account"`
	Title            string                    `json:"title" binding:"required"`
	ApplicantID      uint                      `json:"applicant_id"`
	DeptID           *uint                     `json:"dept_id"`
	ExpenseType      string                    `json:"expense_type" binding:"required"`
	Amount           string                    `json:"amount" binding:"required"`
	OccurDate        string                    `json:"occur_date"`
	Description      string                    `json:"description"`
	Items            []ExpenseItemInput        `json:"items"`
}

// ExpenseItemInput 明细行输入。
type ExpenseItemInput struct {
	ItemType  string `json:"item_type"`
	Amount    string `json:"amount" binding:"required"`
	OccurDate string `json:"occur_date"`
	InvoiceNo string `json:"invoice_no"`
	Remark    string `json:"remark"`
}

func parseExpenseDate(value string) (xtime.DateTime, error) {
	if value == "" {
		return xtime.DateTime{}, nil
	}
	d, err := time.ParseInLocation(time.DateOnly, value, time.Local)
	if err != nil {
		return xtime.DateTime{}, errors.New("日期格式应为 YYYY-MM-DD")
	}
	return xtime.NewDateTime(d), nil
}

func checkedExpenseItems(total decimal.Decimal, inputs []ExpenseItemInput) ([]oamodel.OaExpenseItem, error) {
	if len(inputs) == 0 {
		return nil, errors.New("请至少添加一行费用明细")
	}
	if !total.IsPositive() || total.GreaterThan(decimal.New(99999999999999, -2)) {
		return nil, errors.New("报销总额须大于零且在金额范围内")
	}
	items := make([]oamodel.OaExpenseItem, 0, len(inputs))
	sum := decimal.Zero
	for i, input := range inputs {
		amount, err := decimal.NewFromString(input.Amount)
		if err != nil || !amount.IsPositive() || amount.GreaterThan(total) || !amount.Equal(amount.Truncate(2)) {
			return nil, fmt.Errorf("第%d行金额须大于零、最多两位小数且不超过总额", i+1)
		}
		d, err := parseExpenseDate(input.OccurDate)
		if err != nil {
			return nil, fmt.Errorf("第%d行: %w", i+1, err)
		}
		items = append(items, oamodel.OaExpenseItem{ItemType: strings.TrimSpace(input.ItemType), Amount: amount, InvoiceNo: strings.TrimSpace(input.InvoiceNo), Remark: input.Remark, OccurDate: xtime.NullDateTime(d)})
		sum = sum.Add(amount)
	}
	if !sum.Equal(total) {
		return nil, errors.New("报销总额必须等于费用明细合计")
	}
	return items, nil
}

func validateExpenseType(ctx context.Context, code string) error {
	if strings.TrimSpace(code) == "" || utf8.RuneCountInString(code) > 32 {
		return errors.New("请选择有效的费用类型，编码长度不能超过 32 个字符")
	}
	var item model.SysDictItem
	err := repository.DBFrom(ctx).Model(&model.SysDictItem{}).Select("sys_dict_item.value").
		Joins("JOIN sys_dict d ON d.id = sys_dict_item.dict_id").
		Where("d.code = ? AND d.status = 1 AND d.deleted_at IS NULL", "EXPENSE_TYPE").
		Where("sys_dict_item.value = ? AND sys_dict_item.status = 1", code).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && item.Value != code) {
		return errors.New("费用类型不存在或已停用，请重新选择")
	}
	return err
}

func (s *ExpenseService) Create(ctx context.Context, req *CreateExpenseRequest, userID uint) (*oamodel.OaExpense, error) {
	if userID == 0 || (req.ApplicantID != 0 && req.ApplicantID != userID) {
		return nil, errors.New("只能为本人创建报销单")
	}
	if err := validateExpenseType(ctx, req.ExpenseType); err != nil {
		return nil, err
	}
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil {
		return nil, errors.New("金额格式错误")
	}
	items, err := checkedExpenseItems(amount, req.Items)
	if err != nil {
		return nil, err
	}
	d, err := parseExpenseDate(req.OccurDate)
	if err != nil {
		return nil, err
	}
	var user model.SysUser
	if err := repository.DBFrom(ctx).Select("id", "dept_id").First(&user, userID).Error; err != nil {
		return nil, err
	}
	if req.DeptID != nil && (user.DeptID == nil || *req.DeptID != *user.DeptID) {
		return nil, errors.New("部门须与申请人所属部门一致")
	}
	number, err := numbergen.Generate(ctx, "expense")
	if err != nil {
		return nil, err
	}
	row := &oamodel.OaExpense{ExpenseNo: number, Title: req.Title, ApplicantID: userID, DeptID: user.DeptID, ExpenseType: req.ExpenseType, Amount: amount, OccurDate: d, Description: req.Description, ApprovalStatus: oamodel.ApprovalStatusNone}
	err = repository.Transaction(ctx, func(ctx context.Context) error {
		if err := s.repo.Create(ctx, row); err != nil {
			return err
		}
		account := req.ReceivingAccount
		if account == nil {
			account, err = MyReceivingAccount(ctx, userID)
			if err != nil {
				return err
			}
		}
		if err := saveExpenseAccount(ctx, row.ID, account); err != nil {
			return err
		}
		for i := range items {
			items[i].ExpenseID = row.ID
		}
		return s.itemRepo.BatchCreate(ctx, items)
	})
	return row, err
}

func IsOACashier(ctx context.Context, userID uint) (bool, error) {
	if userID == 0 {
		return false, nil
	}
	var count int64
	err := repository.DBFrom(ctx).Model(&model.SysRole{}).
		Joins("JOIN sys_user_role ur ON ur.sys_role_id = sys_role.id").
		Joins("JOIN sys_user u ON u.id = ur.sys_user_id AND u.status = 1 AND u.deleted_at IS NULL").
		Where("ur.sys_user_id = ? AND sys_role.code = ? AND sys_role.status = 1", userID, "oa_cashier").Count(&count).Error
	return count > 0, err
}

func CanViewExpense(ctx context.Context, id, userID uint) (bool, error) {
	cashier, err := IsOACashier(ctx, userID)
	if err != nil {
		return false, err
	}
	return oarepo.NewExpenseRepo().CanView(ctx, id, userID, cashier)
}

// List 报销单列表(分页)。
func (s *ExpenseService) List(ctx context.Context, page, pageSize int, applicantID uint, expenseNo, title, expenseType, approvalStatus string, paymentStatus int8) ([]oamodel.OaExpense, int64, error) {
	_, _, viewer := datascope.GetScope(ctx)
	cashier, err := IsOACashier(ctx, viewer)
	if err != nil {
		return nil, 0, err
	}
	list, total, err := s.repo.PageList(ctx, page, pageSize, applicantID, expenseNo, title, expenseType, approvalStatus, paymentStatus, viewer, cashier)
	if err != nil {
		return nil, 0, err
	}
	if err := fillExpenseApplicantNames(ctx, list); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func fillExpenseApplicantNames(ctx context.Context, rows []oamodel.OaExpense) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]uint, 0, len(rows))
	seen := make(map[uint]struct{}, len(rows))
	for _, r := range rows {
		if r.ApplicantID == 0 {
			continue
		}
		if _, ok := seen[r.ApplicantID]; !ok {
			seen[r.ApplicantID] = struct{}{}
			ids = append(ids, r.ApplicantID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var users []struct {
		ID   uint
		Name string
	}
	if err := repository.DBFrom(ctx).Table("sys_user").
		Select("id, COALESCE(NULLIF(nickname,''), username) AS name").
		Where("id IN ?", ids).
		Scan(&users).Error; err != nil {
		return err
	}
	names := make(map[uint]string, len(users))
	for _, u := range users {
		names[u.ID] = u.Name
	}
	for i := range rows {
		rows[i].ApplicantName = names[rows[i].ApplicantID]
	}
	return nil
}

// GetByID 报销单详情(含明细行)。
func (s *ExpenseService) GetByID(ctx context.Context, id uint) (*oamodel.ExpenseDetail, error) {
	var detail *oamodel.ExpenseDetail
	err := repository.Transaction(ctx, func(ctx context.Context) error {
		var err error
		detail, err = s.loadVisibleDetail(ctx, id)
		return err
	})
	return detail, err
}

func (s *ExpenseService) loadVisibleDetail(ctx context.Context, id uint) (*oamodel.ExpenseDetail, error) {
	_, _, viewer := datascope.GetScope(ctx)
	visible, err := CanViewExpense(ctx, id, viewer)
	if err != nil {
		return nil, err
	}
	if !visible {
		return nil, errors.New("报销单不存在或无权查看")
	}
	expense, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, repository.NotFoundOr(err, "报销单不存在")
	}
	single := []oamodel.OaExpense{*expense}
	if err := fillExpenseApplicantNames(ctx, single); err != nil {
		return nil, err
	}
	expense.ApplicantName = single[0].ApplicantName
	items, err := s.itemRepo.ListByExpense(ctx, id)
	if err != nil {
		return nil, err
	}
	detail := &oamodel.ExpenseDetail{Expense: *expense, Items: items}
	db := repository.DBFrom(ctx)
	history := db.Table("approval_instance").Where("type = ? AND resource_id = ? AND deleted_at IS NULL", "EXPENSE", id)
	if viewer != expense.ApplicantID {
		assigned := db.Table("approval_task").Select("instance_id").Where("approver_id = ? AND deleted_at IS NULL", viewer)
		access := db.Where("id IN (?)", assigned)
		cashier, err := IsOACashier(ctx, viewer)
		if err != nil {
			return nil, err
		}
		if cashier {
			access = access.Or("approval_status = ?", oamodel.ApprovalStatusApproved)
		}
		history = history.Where(access)
	}
	if err := history.Order("id DESC").Pluck("id", &detail.ApprovalIDs).Error; err != nil {
		return nil, err
	}
	if oamodel.CanEditApproval(expense.ApprovalStatus) {
		if viewer == expense.ApplicantID {
			detail.ReceivingAccount, err = readAccount(ctx, "EXPENSE", id)
			if err != nil {
				return nil, err
			}
		}
	} else if len(detail.ApprovalIDs) > 0 {
		// Never substitute the current profile or an older visible version.
		var latestID uint
		if err := db.Table("approval_instance").Where("type = ? AND resource_id = ? AND deleted_at IS NULL", "EXPENSE", id).Select("MAX(id)").Scan(&latestID).Error; err != nil {
			return nil, err
		}
		if latestID == detail.ApprovalIDs[0] {
			snapshot, err := expenseSubmissionForUser(ctx, id, latestID, viewer)
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
			if err == nil {
				detail.ReceivingAccount = snapshot.ReceivingAccount
			}
		}
	}
	if expense.PaymentStatus == oamodel.PaymentStatusPaid {
		var payment oamodel.OaExpensePayment
		err := repository.DBFrom(ctx).First(&payment, "expense_id = ?", id).Error
		if err == nil {
			detail.Payment = &payment
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	return detail, nil
}

// UpdateExpenseRequest 编辑报销单(仅 NONE/REJECTED 状态可改)。
type UpdateExpenseRequest struct {
	ReceivingAccount *oamodel.ReceivingAccount `json:"receiving_account"`
	Title            string                    `json:"title" binding:"required"`
	DeptID           *uint                     `json:"dept_id"`
	ExpenseType      string                    `json:"expense_type"`
	Amount           string                    `json:"amount"`
	OccurDate        string                    `json:"occur_date"`
	Description      string                    `json:"description"`
	Items            []ExpenseItemInput        `json:"items"`
}

// Update replaces both header and lines under the same lock used at submission.
func (s *ExpenseService) Update(ctx context.Context, id uint, req *UpdateExpenseRequest) error {
	_, _, actor := datascope.GetScope(ctx)
	return repository.Transaction(ctx, func(ctx context.Context) error {
		row, err := s.repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if row.ApplicantID != actor || actor == 0 || !oamodel.CanEditApproval(row.ApprovalStatus) {
			return errors.New("仅申请人可编辑尚未送审或已退回的报销单")
		}
		if req.DeptID != nil && (row.DeptID == nil || *req.DeptID != *row.DeptID) {
			return errors.New("不能修改报销单部门")
		}
		if req.Amount != "" {
			row.Amount, err = decimal.NewFromString(req.Amount)
			if err != nil {
				return errors.New("金额格式错误")
			}
		}
		items, err := checkedExpenseItems(row.Amount, req.Items)
		if err != nil {
			return err
		}
		if req.ExpenseType != "" {
			row.ExpenseType = req.ExpenseType
		}
		if err := validateExpenseType(ctx, row.ExpenseType); err != nil {
			return err
		}
		row.Title = req.Title
		row.Description = req.Description
		if req.OccurDate != "" {
			row.OccurDate, err = parseExpenseDate(req.OccurDate)
			if err != nil {
				return err
			}
		}
		if err := saveExpenseAccount(ctx, id, req.ReceivingAccount); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, row); err != nil {
			return err
		}
		if err := s.itemRepo.DeleteByExpense(ctx, id); err != nil {
			return err
		}
		for i := range items {
			items[i].ExpenseID = id
		}
		return s.itemRepo.BatchCreate(ctx, items)
	})
}

func (s *ExpenseService) Delete(ctx context.Context, id uint) error {
	_, _, actor := datascope.GetScope(ctx)
	return repository.Transaction(ctx, func(ctx context.Context) error {
		row, err := s.repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if actor == 0 || row.ApplicantID != actor || row.ApprovalStatus != oamodel.ApprovalStatusNone {
			return errors.New("仅申请人可删除未提交的报销单")
		}
		if err := s.itemRepo.DeleteByExpense(ctx, id); err != nil {
			return err
		}
		if err := deleteExpenseAccount(ctx, id); err != nil {
			return err
		}
		return s.repo.Delete(ctx, id)
	})
}

type ExpensePaymentRequest struct {
	PaymentDate string `json:"payment_date" binding:"required"`
	VoucherNo   string `json:"voucher_no"`
}

// IsExpenseCashierNode reports whether an approval node represents the cashier payout step.
func IsExpenseCashierNode(nodeName string) bool {
	return strings.Contains(strings.TrimSpace(nodeName), "出纳")
}

func validateExpensePaymentInput(req ExpensePaymentRequest) (xtime.DateTime, string, error) {
	date, err := parseExpenseDate(req.PaymentDate)
	voucher := strings.TrimSpace(req.VoucherNo)
	if err != nil || date.IsZero() {
		return xtime.DateTime{}, "", errors.New("请填写有效的付款日期")
	}
	if utf8.RuneCountInString(voucher) > 100 {
		return xtime.DateTime{}, "", errors.New("记账凭证编号不能超过100字")
	}
	return date, voucher, nil
}

// RecordExpensePaymentFromApproval records bank payment inside the approval engine's transaction
// when the cashier payout node approves an expense.
func RecordExpensePaymentFromApproval(ctx context.Context, id, actor uint, req ExpensePaymentRequest) error {
	date, voucher, err := validateExpensePaymentInput(req)
	if err != nil {
		return err
	}
	row, err := oarepo.NewExpenseRepo().Lock(ctx, id)
	if err != nil {
		return err
	}
	return recordExpensePaymentLocked(ctx, row, actor, req.PaymentDate, date, voucher)
}

func recordExpensePaymentLocked(ctx context.Context, row *oamodel.OaExpense, actor uint, rawDate string, date xtime.DateTime, voucher string) error {
	db := repository.DBFrom(ctx)
	if row.PaymentStatus == oamodel.PaymentStatusPaid {
		var prev oamodel.OaExpensePayment
		err := db.First(&prev, "expense_id = ?", row.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("历史报销单已打款")
		}
		if err != nil {
			return err
		}
		if prev.CashierID == actor && prev.VoucherNo == voucher && prev.PaymentDate.Time().Format(time.DateOnly) == rawDate {
			return nil
		}
		return errors.New("本单已登记付款，请核对原记录")
	}
	payment := oamodel.OaExpensePayment{ExpenseID: row.ID, CashierID: actor, PaymentDate: date, VoucherNo: voucher, RecordedAt: xtime.Now()}
	if err := db.Create(&payment).Error; err != nil {
		return err
	}
	return db.Model(row).Update("payment_status", oamodel.PaymentStatusPaid).Error
}

func (s *ExpenseService) MarkPaid(ctx context.Context, id, actor uint, req ExpensePaymentRequest) error {
	cashier, err := IsOACashier(ctx, actor)
	if err != nil {
		return err
	}
	if !cashier {
		return errors.New("仅指定出纳可登记付款")
	}
	date, voucher, err := validateExpensePaymentInput(req)
	if err != nil {
		return err
	}
	return repository.Transaction(ctx, func(ctx context.Context) error {
		row, err := s.repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if row.ApprovalStatus != oamodel.ApprovalStatusApproved {
			return errors.New("审批通过后才可登记付款")
		}
		return recordExpensePaymentLocked(ctx, row, actor, req.PaymentDate, date, voucher)
	})
}

// ValidateExpenseSubmission runs inside the approval engine's transaction.
func ValidateExpenseSubmission(ctx context.Context, id, actor uint) error {
	svc := NewExpenseService()
	row, err := svc.repo.Lock(ctx, id)
	if err != nil {
		return err
	}
	if actor == 0 || row.ApplicantID != actor || !oamodel.CanEditApproval(row.ApprovalStatus) {
		return errors.New("仅申请人可提交可编辑的报销单")
	}
	if strings.TrimSpace(row.Title) == "" || row.OccurDate.IsZero() {
		return errors.New("报销标题和费用发生日期必填")
	}
	if err := validateExpenseType(ctx, row.ExpenseType); err != nil {
		return err
	}
	account, err := readAccount(ctx, "EXPENSE", id)
	if err != nil {
		return err
	}
	if err := validateAccount(account, true); err != nil {
		return err
	}
	items, err := svc.itemRepo.ListByExpense(ctx, id)
	if err != nil {
		return err
	}
	attachments, err := repository.NewAttachmentRepo().ListByResource(ctx, "EXPENSE", id)
	if err != nil {
		return err
	}
	evidence := map[string]bool{}
	for _, att := range attachments {
		if att.Visibility == "private" && att.Size > 0 && att.ObjectKey != "" && att.UploaderID == actor {
			evidence[att.Kind] = true
		}
	}
	return validateExpenseSubmission(*row, items, evidence)
}

func validateExpenseSubmission(row oamodel.OaExpense, items []oamodel.OaExpenseItem, evidence map[string]bool) error {
	switch row.ExpenseType {
	case oamodel.ExpenseTypeOffice:
		if !evidence["PURCHASE_APPROVAL"] || !evidence["SALES_LIST"] || !evidence["INVOICE"] {
			return errors.New("办公用品须附采购申请、发票及货物销售清单")
		}
	case oamodel.ExpenseTypeCommunication:
		if !evidence["INVOICE"] {
			return errors.New("通讯费须附发票")
		}
	case oamodel.ExpenseTypeTransport:
		if !evidence["VOUCHER"] && !evidence["INVOICE"] {
			return errors.New("市内交通须附车票或发票")
		}
	default:
		if !evidence["VOUCHER"] && !evidence["INVOICE"] {
			return errors.New("请上传与本次报销相关的发票或其他原始凭证")
		}
	}
	if len(items) == 0 {
		return errors.New("请添加费用明细")
	}
	sum := decimal.Zero
	for i, it := range items {
		if !it.Amount.IsPositive() || !it.Amount.Equal(it.Amount.Truncate(2)) {
			return fmt.Errorf("第%d行金额无效", i+1)
		}
		if strings.TrimSpace(it.ItemType) == "" {
			return fmt.Errorf("请填写第%d行费用名称", i+1)
		}
		if (row.ExpenseType == oamodel.ExpenseTypeOffice || row.ExpenseType == oamodel.ExpenseTypeCommunication) && strings.TrimSpace(it.InvoiceNo) == "" {
			return fmt.Errorf("请填写第%d行的发票号码", i+1)
		}
		sum = sum.Add(it.Amount)
	}
	if !sum.Equal(row.Amount) {
		return errors.New("报销总额必须等于费用明细合计")
	}
	return nil
}
