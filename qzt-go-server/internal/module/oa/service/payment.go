package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"qzt-go-server/internal/model"
	oa "qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/repository"
	apprrepo "qzt-go-server/internal/repository/approval"
	"qzt-go-server/pkg/xtime"
)

const (
	paymentOrdinary       = "ORDINARY"
	paymentAccountChange  = "ACCOUNT_CHANGE"
	paymentBankRetry      = "BANK_RETRY"
	paymentCategorySalary = "SALARY"
)

func isSalaryPayment(category string) bool {
	return category == paymentCategorySalary
}

type PaymentInput = oa.PaymentTerms

type PaymentService struct{}

func NewPaymentService() *PaymentService { return &PaymentService{} }

var paymentAmount = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,2})?$`)
var paymentAccount = regexp.MustCompile(`^[0-9A-Za-z-]{4,64}$`)
var paymentOrdinaryLimit = decimal.NewFromInt(5000000)
var errPaymentAccess = errors.New("请款单不存在或无权访问")

// 历史购买服务包含非技术类服务，保留原有编码和含义。
func paymentCategoryLabel(db *gorm.DB, code string) (string, error) {
	if code == "" {
		return "", nil
	}
	if code == "SERVICE" {
		return "购买服务", nil
	}
	if utf8.RuneCountInString(code) > 16 {
		return "", errors.New("请款类别编码不能超过 16 个字符")
	}
	var item model.SysDictItem
	err := db.Model(&model.SysDictItem{}).Select("sys_dict_item.label").
		Joins("JOIN sys_dict d ON d.id = sys_dict_item.dict_id").
		Where("d.code = ? AND d.status = 1 AND d.deleted_at IS NULL", "OA_PAYMENT_CATEGORY").
		Where("sys_dict_item.value = ? AND sys_dict_item.status = 1", code).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", errors.New("请选择有效的请款类别")
	}
	return item.Label, err
}

func normalizePayment(input PaymentInput) (PaymentInput, error) {
	input.Category = strings.TrimSpace(input.Category)
	input.Beneficiary = strings.TrimSpace(input.Beneficiary)
	input.Bank = strings.TrimSpace(input.Bank)
	input.AccountNo = strings.ReplaceAll(strings.TrimSpace(input.AccountNo), " ", "")
	input.Purpose = strings.TrimSpace(input.Purpose)
	input.Basis = strings.TrimSpace(input.Basis)
	input.CategoryLabel = ""
	if utf8.RuneCountInString(input.Beneficiary) > 150 || utf8.RuneCountInString(input.Bank) > 150 || utf8.RuneCountInString(input.Purpose) > 500 || utf8.RuneCountInString(input.Basis) > 500 {
		return input, errors.New("收款单位和银行限 150 字，用途和付款依据限 500 字")
	}
	if input.AccountNo != "" && !paymentAccount.MatchString(input.AccountNo) {
		return input, errors.New("收款账号格式不正确")
	}
	if input.Amount == "" {
		input.Amount = "0"
	}
	if !paymentAmount.MatchString(input.Amount) {
		return input, errors.New("请填写有效金额，最多两位小数")
	}
	amount, err := decimal.NewFromString(input.Amount)
	if err != nil {
		return input, errors.New("金额无效")
	}
	input.Amount = amount.StringFixed(2)
	if isSalaryPayment(input.Category) {
		input.Beneficiary, input.Bank, input.AccountNo = "", "", ""
		input.OrdinaryNonRelated = false
	}
	return input, nil
}

func validatePaymentTerms(terms PaymentInput) error {
	if terms.Category == "" || terms.Purpose == "" || terms.Basis == "" || terms.Amount == "0.00" {
		if isSalaryPayment(terms.Category) {
			return errors.New("请补齐请款类别、金额、用途及付款依据")
		}
		return errors.New("请补齐请款类别、金额、用途、收款信息及付款依据")
	}
	if !isSalaryPayment(terms.Category) && (terms.Beneficiary == "" || terms.Bank == "" || terms.AccountNo == "") {
		return errors.New("请补齐请款类别、金额、用途、收款信息及付款依据")
	}
	return nil
}

func newPayment(input PaymentInput, applicantID uint) *oa.PaymentRequest {
	return &oa.PaymentRequest{
		RequestNo: "QK-" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")), Kind: paymentOrdinary,
		ApplicantID: applicantID, OwnerID: applicantID, PaymentTerms: input,
		ApprovalStatus: oa.ApprovalStatusNone, SettlementStatus: "UNPAID",
	}
}

func (s *PaymentService) Create(ctx context.Context, userID uint, input PaymentInput) (*oa.PaymentRequest, error) {
	if userID == 0 {
		return nil, errPaymentAccess
	}
	terms, err := normalizePayment(input)
	if err != nil {
		return nil, err
	}
	if _, err := paymentCategoryLabel(repository.DBFrom(ctx), terms.Category); err != nil {
		return nil, err
	}
	if err := validatePaymentTerms(terms); err != nil {
		return nil, err
	}
	row := newPayment(terms, userID)
	return row, repository.DBFrom(ctx).Create(row).Error
}

func paymentLocked(tx *gorm.DB, id uint) (*oa.PaymentRequest, error) {
	var row oa.PaymentRequest
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, id).Error
	return &row, repository.NotFoundOr(err, "请款单不存在")
}

func (s *PaymentService) Update(ctx context.Context, id, userID uint, input PaymentInput) error {
	terms, err := normalizePayment(input)
	if err != nil {
		return err
	}
	return repository.Transaction(ctx, func(ctx context.Context) error {
		tx := repository.DBFrom(ctx)
		row, err := paymentLocked(tx, id)
		if err != nil {
			return err
		}
		if row.ApplicantID != userID || !oa.CanEditApproval(row.ApprovalStatus) || row.SettlementStatus != "UNPAID" {
			return errors.New("只有经办人可以编辑待提交的请款单")
		}
		switch row.Kind {
		case paymentBankRetry:
			return errors.New("网银退回重办须沿用原批准单据")
		case paymentAccountChange:
			original, err := normalizePayment(row.PaymentTerms)
			if err != nil {
				return err
			}
			if (input.Amount != "" && terms.Amount != original.Amount) || (input.Purpose != "" && terms.Purpose != original.Purpose) || (input.Basis != "" && terms.Basis != original.Basis) || (input.Category != "" && terms.Category != original.Category) {
				return errors.New("账户变更只能修改收款单位、开户行和账号")
			}
			if terms.Beneficiary == "" || terms.Bank == "" || terms.AccountNo == "" {
				return errors.New("请补齐收款单位、开户行和收款账号")
			}
			row.Beneficiary, row.Bank, row.AccountNo = terms.Beneficiary, terms.Bank, terms.AccountNo
		default:
			if _, err := paymentCategoryLabel(tx, terms.Category); err != nil {
				return err
			}
			if err := validatePaymentTerms(terms); err != nil {
				return err
			}
			row.PaymentTerms = terms
		}
		return tx.Save(row).Error
	})
}

// Current payment access is scoped to its latest approval. When an applicant
// starts revising a rejected draft, previous reviewers retain their snapshots only.
func paymentScope(ctx context.Context, userID uint) (*gorm.DB, error) {
	cashier, err := IsOACashier(ctx, userID)
	if err != nil {
		return nil, err
	}
	db := repository.DBFrom(ctx)
	currentTasks := db.Table("approval_instance i").Select("i.resource_id").
		Joins("JOIN approval_task t ON i.id=t.instance_id").
		Joins("JOIN oa_payment_request r ON r.id=i.resource_id AND r.deleted_at IS NULL").
		Where("i.type IN ? AND i.deleted_at IS NULL AND t.deleted_at IS NULL AND (t.approver_id=? OR t.delegator_id=?)", []string{"PAYMENT", "PAYMENT_RETRY"}, userID, userID).
		Where("r.approval_status IN ? AND i.id=(SELECT MAX(latest.id) FROM approval_instance latest WHERE latest.resource_id=i.resource_id AND latest.type=i.type AND latest.deleted_at IS NULL)", []string{oa.ApprovalStatusApproving, oa.ApprovalStatusApproved})
	parents := db.Model(&oa.PaymentRequest{}).Select("parent_id").Where("parent_id IS NOT NULL AND id IN (?)", currentTasks)
	return db.Model(&oa.PaymentRequest{}).Where("(applicant_id=? OR owner_id=? OR id IN (?) OR id IN (?) OR (? AND approval_status=?))", userID, userID, currentTasks, parents, cashier, oa.ApprovalStatusApproved), nil
}

// Historical snapshots retain the submitted terms and per-instance audience.
// A cashier or reviewer of a correction may inspect the final approved source.
func paymentSnapshotScope(ctx context.Context, id, userID uint) (*gorm.DB, error) {
	db := repository.DBFrom(ctx)
	live, err := CanViewPayment(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	assigned := db.Table("approval_task t").Select("t.instance_id").
		Where("t.deleted_at IS NULL AND (t.approver_id=? OR t.delegator_id=?)", userID, userID)
	return db.Model(&oa.PaymentSubmission{}).
		Joins("JOIN oa_payment_request r ON r.id=oa_payment_submission.request_id AND r.deleted_at IS NULL").
		Where("oa_payment_submission.request_id=? AND (r.owner_id=? OR r.applicant_id=? OR instance_id IN (?) OR (? AND r.approval_status=? AND instance_id=(SELECT MAX(last.instance_id) FROM oa_payment_submission last WHERE last.request_id=r.id)))", id, userID, userID, assigned, live, oa.ApprovalStatusApproved), nil
}

func CanViewPayment(ctx context.Context, id, userID uint) (bool, error) {
	q, err := paymentScope(ctx, userID)
	if err != nil {
		return false, err
	}
	var count int64
	err = q.Where("id=?", id).Count(&count).Error
	return count == 1, err
}

type PaymentApprovalStep struct {
	InstanceID uint            `json:"instance_id"`
	NodeName   string          `json:"node_name"`
	Approver   string          `json:"approver"`
	Result     string          `json:"result"`
	Comment    string          `json:"comment"`
	HandledAt  *xtime.DateTime `json:"handled_at"`
}

type PaymentDetail struct {
	oa.PaymentRequest
	ApplicantName  string                 `json:"applicant_name"`
	DepartmentName string                 `json:"department_name"`
	CashierName    string                 `json:"cashier_name"`
	ReturnOperator string                 `json:"return_operator"`
	ApprovalSteps  []PaymentApprovalStep  `json:"approval_steps"`
	Submissions    []oa.PaymentSubmission `json:"submissions"`
	SuccessorID    uint                   `json:"successor_id"`
}

func (s *PaymentService) Get(ctx context.Context, id, userID uint) (*PaymentDetail, error) {
	q, err := paymentScope(ctx, userID)
	if err != nil {
		return nil, err
	}
	var row oa.PaymentRequest
	if err = q.First(&row, id).Error; err != nil {
		return nil, repository.NotFoundOr(err, "%s", errPaymentAccess)
	}
	d := &PaymentDetail{PaymentRequest: row}
	snapshots, err := paymentSnapshotScope(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if err = snapshots.Order("oa_payment_submission.id DESC").Find(&d.Submissions).Error; err != nil {
		return nil, err
	}
	if err := d.loadProgress(repository.DBFrom(ctx)); err != nil {
		return nil, err
	}
	childScope, err := paymentScope(ctx, userID)
	if err != nil {
		return nil, err
	}
	err = childScope.Select("id").Where("parent_id=?", id).Scan(&d.SuccessorID).Error
	return d, err
}

func (d *PaymentDetail) loadProgress(db *gorm.DB) error {
	var people []struct {
		ID         uint
		Name       string
		Department string
	}
	err := db.Table("sys_user u").
		Select("u.id, COALESCE(NULLIF(u.nickname,''),u.username) AS name, dept.name AS department").
		Joins("LEFT JOIN hrm_department dept ON dept.id=u.dept_id AND dept.deleted_at IS NULL").
		Where("u.id IN ?", []uint{d.ApplicantID, d.PaidBy, d.ReturnBy}).Scan(&people).Error
	if err != nil {
		return err
	}
	for _, person := range people {
		if person.ID == d.ApplicantID {
			d.ApplicantName, d.DepartmentName = person.Name, person.Department
		}
		if person.ID == d.PaidBy {
			d.CashierName = person.Name
		}
		if person.ID == d.ReturnBy {
			d.ReturnOperator = person.Name
		}
	}

	// 只能展示本次访问可见的送审版本，不能按单号读取其他轮次的审批意见。
	var ids []uint
	for _, submission := range d.Submissions {
		if submission.InstanceID != nil {
			ids = append(ids, *submission.InstanceID)
		}
	}
	d.ApprovalSteps = []PaymentApprovalStep{}
	if len(ids) == 0 {
		return nil
	}
	return db.Table("approval_task t").
		Select("t.instance_id, n.name AS node_name, COALESCE(NULLIF(u.nickname,''),u.username) AS approver, COALESCE(r.result,t.status) AS result, r.comment, r.created_at AS handled_at").
		Joins("LEFT JOIN approval_node n ON n.id=t.node_id").
		Joins("LEFT JOIN sys_user u ON u.id=t.approver_id").
		Joins("LEFT JOIN approval_record r ON r.instance_id=t.instance_id AND r.task_id=t.id AND r.deleted_at IS NULL").
		Where("t.instance_id IN ? AND t.deleted_at IS NULL", ids).
		Where("r.id IS NOT NULL OR t.status IN ('APPROVING','PENDING')").
		Order("t.instance_id, t.id, r.id").Scan(&d.ApprovalSteps).Error
}

type PaymentListItem struct {
	oa.PaymentRequest
	ApplicantName string `json:"applicant_name" gorm:"-"`
}

type PaymentPage struct {
	List    []PaymentListItem `json:"list"`
	Total   int64             `json:"total"`
	Cashier bool              `json:"cashier"`
}

func (s *PaymentService) List(ctx context.Context, userID uint, page, size int, queue string) (*PaymentPage, error) {
	q, err := paymentScope(ctx, userID)
	if err != nil {
		return nil, err
	}
	isCashier, err := IsOACashier(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := PaymentPage{Cashier: isCashier}
	switch queue {
	case "mine":
		q = q.Where("(applicant_id=? OR owner_id=?)", userID, userID)
	case "cashier":
		if !isCashier {
			return nil, errors.New("仅出纳可访问待付款列表")
		}
		q = q.Where("approval_status=? AND settlement_status=?", oa.ApprovalStatusApproved, "UNPAID")
	case "", "all":
	default:
		return nil, errors.New("未知的列表筛选")
	}
	if err = q.Count(&out.Total).Error; err != nil {
		return nil, err
	}
	// Keep full account numbers out of the list response.
	if err := q.Omit("AccountNo").Order("id DESC").Limit(size).Offset((page - 1) * size).Find(&out.List).Error; err != nil {
		return nil, err
	}
	ids := make([]uint, len(out.List))
	for i := range out.List {
		ids[i] = out.List[i].ApplicantID
	}
	names, err := apprrepo.ScanUserNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range out.List {
		out.List[i].ApplicantName = names[out.List[i].ApplicantID]
	}
	return &out, nil
}

// ValidatePaymentSubmission is called inside the approval engine's push transaction.
// The lock and immutable snapshot are committed together with the approval instance.
func ValidatePaymentSubmission(tx *gorm.DB, formType string, id, userID uint) error {
	row, err := paymentLocked(tx, id)
	if err != nil {
		return err
	}
	if row.ApplicantID != userID || !oa.CanEditApproval(row.ApprovalStatus) || row.SettlementStatus != "UNPAID" {
		return errors.New("当前用户或单据状态不允许提交请款")
	}
	expected := "PAYMENT"
	if row.Kind == paymentBankRetry {
		expected = "PAYMENT_RETRY"
	}
	if formType != expected {
		return errors.New("请款单与审批流程不匹配")
	}
	terms, err := normalizePayment(row.PaymentTerms)
	if err != nil {
		return err
	}
	if err := validatePaymentTerms(terms); err != nil {
		return err
	}
	terms.CategoryLabel, err = paymentCategoryLabel(tx, terms.Category)
	if err != nil {
		return err
	}
	amount, _ := decimal.NewFromString(terms.Amount)
	if isSalaryPayment(terms.Category) {
		if amount.GreaterThan(paymentOrdinaryLimit) {
			return errors.New("单笔工资请款金额不能超过 500 万元")
		}
	} else if !terms.OrdinaryNonRelated || amount.GreaterThan(paymentOrdinaryLimit) {
		return errors.New("请款试点仅受理单笔不超过 500 万元的普通非关联采购或服务，其他事项请按现行制度办理")
	}
	var exception *oa.PaymentExceptionData
	if row.Kind != paymentOrdinary {
		if row.ParentID == nil {
			return errors.New("账户变更缺少原请款单")
		}
		var parent oa.PaymentRequest
		if err := tx.First(&parent, *row.ParentID).Error; err != nil {
			return err
		}
		exception = &oa.PaymentExceptionData{Kind: row.Kind, SourceNo: parent.RequestNo, PreviousTerms: parent.PaymentTerms, Date: row.ReturnDate, Reason: row.ReturnReason}
		if row.Kind == paymentAccountChange && terms.AccountNo == parent.AccountNo && terms.Beneficiary == parent.Beneficiary && terms.Bank == parent.Bank {
			return errors.New("请填写已更正的收款资料")
		}
	}
	var evidence []oa.PaymentEvidence
	err = tx.Model(&model.SysAttachment{}).Select("id,file_name,object_key").
		Where("biz_type=? AND resource_id=? AND visibility=? AND object_key<>'' AND size>0 AND kind=? AND uploader_id=?", "PAYMENT", id, "private", "VOUCHER", userID).Order("id").Find(&evidence).Error
	if err != nil {
		return err
	}
	if len(evidence) == 0 {
		return errors.New("提交前请上传本次付款或变更的依据文件")
	}
	return tx.Create(&oa.PaymentSubmission{RequestID: id, SubmittedBy: userID, Terms: terms, Evidence: evidence, ExceptionData: exception}).Error
}

// BindPaymentSubmission runs in the same transaction and under the same resource
// lock as ValidatePaymentSubmission. A later re-submission gets its own instance.
func BindPaymentSubmission(ctx context.Context, id, instanceID uint) error {
	if instanceID == 0 {
		return errors.New("缺少审批实例")
	}
	r := repository.DBFrom(ctx).Model(&oa.PaymentSubmission{}).Where("request_id=? AND instance_id IS NULL", id).Update("instance_id", instanceID)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return errors.New("请款送审快照关联失败")
	}
	return nil
}

type PaymentSubmissionView struct {
	oa.PaymentSubmission
	IsHistorical bool `json:"is_historical"`
}

func GetPaymentSubmission(ctx context.Context, id, instanceID, userID uint) (*PaymentSubmissionView, error) {
	q, err := paymentSnapshotScope(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	var snapshot PaymentSubmissionView
	err = q.Where("oa_payment_submission.instance_id=?", instanceID).
		Select(`oa_payment_submission.*, (r.settlement_status='RETURNED' OR EXISTS (
			SELECT 1 FROM oa_payment_submission newer
			WHERE newer.request_id=r.id AND newer.id>oa_payment_submission.id
		)) AS is_historical`).First(&snapshot).Error
	return &snapshot, repository.NotFoundOr(err, "未找到本次送审快照")
}

// PaymentSnapshotEvidence returns only the immutable key captured in this
// participant's approved/submitted version; never trust an object key from the URL.
func PaymentSnapshotEvidence(ctx context.Context, id, instanceID, attachmentID, userID uint) (string, error) {
	snapshot, err := GetPaymentSubmission(ctx, id, instanceID, userID)
	if err != nil {
		return "", err
	}
	for _, e := range snapshot.Evidence {
		if e.ID == attachmentID {
			return e.ObjectKey, nil
		}
	}
	return "", errors.New("该附件不属于本次送审记录")
}

type PaymentReceipt struct {
	Date      string `json:"date"`
	ReceiptNo string `json:"receipt_no"`
}

func validPaymentDate(value string) bool {
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

func requirePaymentCashier(ctx context.Context, userID uint) error {
	ok, err := IsOACashier(ctx, userID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("仅指定出纳可办理付款或退回登记")
	}
	return nil
}

func (s *PaymentService) MarkPaid(ctx context.Context, id, userID uint, input PaymentReceipt) error {
	input.ReceiptNo = strings.TrimSpace(input.ReceiptNo)
	if !validPaymentDate(input.Date) {
		return errors.New("请填写正确的实际付款日期")
	}
	if utf8.RuneCountInString(input.ReceiptNo) > 100 {
		return errors.New("银行回单编号不能超过 100 字")
	}
	return repository.Transaction(ctx, func(ctx context.Context) error {
		tx := repository.DBFrom(ctx)
		if err := requirePaymentCashier(ctx, userID); err != nil {
			return err
		}
		row, err := paymentLocked(tx, id)
		if err != nil {
			return err
		}
		if row.SettlementStatus == "PAID" && row.ReceiptNo == input.ReceiptNo && row.PaidDate == input.Date {
			return nil
		}
		if row.ApprovalStatus != oa.ApprovalStatusApproved || row.SettlementStatus != "UNPAID" {
			return errors.New("仅已批准且待付款的单据可登记付款")
		}
		row.PaidBy, row.PaidDate, row.ReceiptNo, row.SettlementStatus = userID, input.Date, input.ReceiptNo, "PAID"
		return tx.Save(row).Error
	})
}

type PaymentReturn struct {
	Kind   string `json:"kind"`
	Date   string `json:"date"`
	Reason string `json:"reason"`
}

func (s *PaymentService) Return(ctx context.Context, id, userID uint, input PaymentReturn) (*oa.PaymentRequest, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	if (input.Kind != paymentAccountChange && input.Kind != paymentBankRetry) || input.Reason == "" || utf8.RuneCountInString(input.Reason) > 500 || !validPaymentDate(input.Date) {
		return nil, errors.New("请填写退回类型、日期及原因（限 500 字）")
	}
	var child *oa.PaymentRequest
	err := repository.Transaction(ctx, func(ctx context.Context) error {
		if err := requirePaymentCashier(ctx, userID); err != nil {
			return err
		}
		tx := repository.DBFrom(ctx)
		row, err := paymentLocked(tx, id)
		if err != nil {
			return err
		}
		if row.ApprovalStatus != oa.ApprovalStatusApproved {
			return errors.New("仅已批准的单据可办理付款退回")
		}
		if isSalaryPayment(row.Category) && input.Kind == paymentAccountChange {
			return errors.New("工资请款无单一收款账户，如需重办请选择网银退回重办")
		}
		if row.SettlementStatus == "RETURNED" {
			var existing oa.PaymentRequest
			if err := tx.Where("parent_id=?", id).First(&existing).Error; err != nil {
				return err
			}
			if existing.Kind != input.Kind || existing.ReturnDate != input.Date || existing.ReturnReason != input.Reason {
				return errors.New("原单已登记其他退回事项")
			}
			child = &existing
			return nil
		}
		if row.SettlementStatus != "PAID" && row.SettlementStatus != "UNPAID" {
			return errors.New("单据状态不允许办理付款退回")
		}
		if row.PaidDate != "" && input.Date < row.PaidDate {
			return errors.New("退回日期不能早于付款日期")
		}
		submitter := row.OwnerID
		if input.Kind == paymentBankRetry {
			submitter = userID
		}
		child = newPayment(row.PaymentTerms, submitter)
		child.OwnerID, child.ParentID, child.Kind = row.OwnerID, &row.ID, input.Kind
		child.ReturnBy, child.ReturnDate, child.ReturnReason = userID, input.Date, input.Reason
		if err := tx.Create(child).Error; err != nil {
			return err
		}
		return tx.Model(row).Update("settlement_status", "RETURNED").Error
	})
	return child, err
}
