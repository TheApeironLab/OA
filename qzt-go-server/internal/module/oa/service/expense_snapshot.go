package service

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	appr "qzt-go-server/internal/model/approval"

	"qzt-go-server/internal/model"
	oa "qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/repository"
	oarepo "qzt-go-server/internal/repository/oa"
)

// ExpenseApprovalSnapshot captures exactly what was submitted in an instance.
type ExpenseApprovalSnapshot struct {
	ReceivingAccount *oa.ReceivingAccount  `json:"receiving_account,omitempty"`
	Expense          oa.OaExpense          `json:"expense"`
	Items            []oa.OaExpenseItem    `json:"items"`
	Evidence         []model.SysAttachment `json:"evidence"`
}

type expenseSubmission struct {
	InstanceID uint `gorm:"primaryKey;autoIncrement:false"`
	ExpenseID  uint
	Document   string `gorm:"type:json"`
}

func (expenseSubmission) TableName() string { return "oa_expense_submission" }

// BindExpenseApproval runs in the transaction holding the expense row lock.
func BindExpenseApproval(ctx context.Context, id, instanceID uint) error {
	row, err := oarepo.NewExpenseRepo().GetByID(ctx, id)
	if err != nil {
		return err
	}
	items, err := oarepo.NewExpenseItemRepo().ListByExpense(ctx, id)
	if err != nil {
		return err
	}
	evidence, err := repository.NewAttachmentRepo().ListByResource(ctx, "EXPENSE", id)
	if err != nil {
		return err
	}
	account, err := readAccount(ctx, "EXPENSE", id)
	if err != nil {
		return err
	}
	if err := validateAccount(account, true); err != nil {
		return err
	}
	document, err := json.Marshal(ExpenseApprovalSnapshot{ReceivingAccount: account, Expense: *row, Items: items, Evidence: evidence})
	if err != nil {
		return err
	}
	return accountDB(ctx).Create(&expenseSubmission{InstanceID: instanceID, ExpenseID: id, Document: string(document)}).Error
}

// ReadExpenseSnapshot expects the caller to have checked access to this approval instance.
func ReadExpenseSnapshot(ctx context.Context, instanceID uint) (*ExpenseApprovalSnapshot, error) {
	var submission expenseSubmission
	if err := repository.DBFrom(ctx).First(&submission, "instance_id = ?", instanceID).Error; err != nil {
		return nil, err
	}
	var snapshot ExpenseApprovalSnapshot
	if err := json.Unmarshal([]byte(submission.Document), &snapshot); err != nil {
		return nil, err
	}
	return &snapshot, nil
}

// ExpenseSubmissionForUser restricts access to the person who submitted this
// version, its assigned reviewers, and the cashier settling an approved version.
func ExpenseSubmissionForUser(ctx context.Context, expenseID, instanceID, actor uint) (*ExpenseApprovalSnapshot, error) {
	snapshot, err := expenseSubmissionForUser(ctx, expenseID, instanceID, actor)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errors.New("该历史审批没有保存送审版本")
	}
	return snapshot, err
}

func expenseSubmissionForUser(ctx context.Context, expenseID, instanceID, actor uint) (*ExpenseApprovalSnapshot, error) {
	denied := errors.New("此审批版本不存在或无权访问")
	if actor == 0 || expenseID == 0 || instanceID == 0 {
		return nil, denied
	}
	db := repository.DBFrom(ctx)
	var instance appr.ApprovalInstance
	if err := db.Where("type = ? AND resource_id = ?", "EXPENSE", expenseID).First(&instance, instanceID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, denied
		}
		return nil, err
	}
	if instance.SubmitterID != actor {
		var n int64
		if err := db.Model(&appr.ApprovalTask{}).Where("instance_id = ? AND approver_id = ?", instanceID, actor).Count(&n).Error; err != nil {
			return nil, err
		}
		if n == 0 {
			if instance.ApprovalStatus != "APPROVED" {
				return nil, denied
			}
			yes, err := IsOACashier(ctx, actor)
			if err != nil {
				return nil, err
			}
			if !yes {
				return nil, denied
			}
		}
	}
	snapshot, err := ReadExpenseSnapshot(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	if err := filterSubmittedAccount(ctx, &instance, actor, snapshot.ReceivingAccount); err != nil {
		return nil, err
	}
	if snapshot.Expense.ID != expenseID {
		return nil, denied
	}
	return snapshot, nil
}
