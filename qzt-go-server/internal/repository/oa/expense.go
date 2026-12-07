package oa

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	oamodel "qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/repository"
)

// expense.go OA 报销 repository。

func repoDB(ctx context.Context) *gorm.DB { return repository.DBFrom(ctx) }

// CountLike 统计 model 表中 column 列 LIKE pattern 且非空的记录数(编号规则
// 序号推算用)。model 为表对应的 model 实例,column 为服务端常量列名(非客户端输入)。
// 必须 Unscoped 计软删行:唯一键不豁免软删行,若计数滤掉软删行会导致序号回退,
// 新生成的单号与软删行撞唯一键,当天同类型单据全部无法创建。
func CountLike(ctx context.Context, model any, column, pattern string) (int64, error) {
	var n int64
	err := repoDB(ctx).Unscoped().Model(model).
		Where(column+" LIKE ?", pattern).
		Where(column + " != ''").
		Count(&n).Error
	return n, err
}

// ExpenseRepo 报销单主表。
type ExpenseRepo struct {
	repository.BaseRepo[oamodel.OaExpense]
}

func NewExpenseRepo() *ExpenseRepo { return &ExpenseRepo{} }

// PageList 分页查询(支持单号/标题模糊 + 申请人/类型/审批状态/打款状态过滤)。
func (r *ExpenseRepo) PageList(ctx context.Context, page, pageSize int, applicantID uint, expenseNo, title, expenseType, approvalStatus string, paymentStatus int8, viewerID uint, cashier bool) ([]oamodel.OaExpense, int64, error) {
	var list []oamodel.OaExpense
	q := visibleExpenses(ctx, viewerID, cashier)
	if expenseNo != "" {
		q = q.Where("expense_no LIKE ?", "%"+expenseNo+"%")
	}
	if title != "" {
		q = q.Where("title LIKE ?", "%"+title+"%")
	}
	if applicantID > 0 {
		q = q.Where("applicant_id = ?", applicantID)
	}
	if expenseType != "" {
		q = q.Where("expense_type = ?", expenseType)
	}
	if approvalStatus != "" {
		q = q.Where("approval_status = ?", approvalStatus)
	}
	if paymentStatus >= 0 {
		q = q.Where("payment_status = ?", paymentStatus)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

func (r *ExpenseRepo) Update(ctx context.Context, m *oamodel.OaExpense) error {
	return r.BaseRepo.Update(ctx, m, "Title", "DeptID", "ExpenseType", "Amount", "OccurDate", "Description")
}

// ── 明细行 ──

type ExpenseItemRepo struct {
	repository.BaseRepo[oamodel.OaExpenseItem]
}

func NewExpenseItemRepo() *ExpenseItemRepo { return &ExpenseItemRepo{} }

func (r *ExpenseItemRepo) ListByExpense(ctx context.Context, expenseID uint) ([]oamodel.OaExpenseItem, error) {
	var list []oamodel.OaExpenseItem
	err := repoDB(ctx).Where("expense_id = ?", expenseID).Order("id ASC").Find(&list).Error
	return list, err
}

func (r *ExpenseItemRepo) DeleteByExpense(ctx context.Context, expenseID uint) error {
	return repoDB(ctx).Where("expense_id = ?", expenseID).Delete(&oamodel.OaExpenseItem{}).Error
}

func (r *ExpenseItemRepo) BatchCreate(ctx context.Context, items []oamodel.OaExpenseItem) error {
	if len(items) == 0 {
		return nil
	}
	return repoDB(ctx).Create(&items).Error
}

func visibleExpenses(ctx context.Context, viewerID uint, cashier bool) *gorm.DB {
	q := repoDB(ctx).Model(&oamodel.OaExpense{})
	if viewerID == 0 {
		return q.Where("1=0")
	}
	assigned := repoDB(ctx).Table("approval_instance ai").Select("ai.resource_id").
		Joins("JOIN approval_task t ON t.instance_id = ai.id AND t.deleted_at IS NULL").
		Where("ai.type = 'EXPENSE' AND ai.deleted_at IS NULL AND t.approver_id = ?", viewerID).
		Where("((ai.approval_status = ? AND oa_expense.approval_status = ?) OR (ai.approval_status = ? AND oa_expense.approval_status = ?))", "APPROVING", "APPROVING", "APPROVED", "APPROVED").
		Where("ai.id = (SELECT MAX(latest.id) FROM approval_instance latest WHERE latest.type = ai.type AND latest.resource_id = ai.resource_id AND latest.deleted_at IS NULL)")
	visible := repoDB(ctx).Where("applicant_id = ? OR id IN (?)", viewerID, assigned)
	if cashier {
		visible = visible.Or("approval_status = ?", oamodel.ApprovalStatusApproved)
	}
	return q.Where(visible)
}

func (r *ExpenseRepo) CanView(ctx context.Context, id, viewerID uint, cashier bool) (bool, error) {
	var n int64
	err := visibleExpenses(ctx, viewerID, cashier).Where("id = ?", id).Count(&n).Error
	return n != 0, err
}

func (r *ExpenseRepo) Lock(ctx context.Context, id uint) (*oamodel.OaExpense, error) {
	var row oamodel.OaExpense
	err := repoDB(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, id).Error
	return &row, repository.NotFoundOr(err, "报销单不存在")
}
