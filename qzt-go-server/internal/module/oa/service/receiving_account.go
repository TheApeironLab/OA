package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	appr "qzt-go-server/internal/model/approval"
	oa "qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/repository"
)

type receivingAccountRow struct {
	ScopeType           string `gorm:"primaryKey"`
	SubjectID           uint   `gorm:"primaryKey;autoIncrement:false"`
	oa.ReceivingAccount `gorm:"embedded"`
}

func (receivingAccountRow) TableName() string { return "oa_receiving_account" }

// Avoid interpolating bank details into slow query or error logs.
func accountDB(ctx context.Context) *gorm.DB {
	return repository.DBFrom(ctx).Session(&gorm.Session{Logger: logger.Discard})
}

var accountDigits = regexp.MustCompile("^[0-9]{6,32}$")

func validateAccount(a *oa.ReceivingAccount, isRequired bool) error {
	if a == nil {
		return errors.New("请编辑报销单，补全收款人姓名、所属银行、开户行和银行卡号")
	}
	a.AccountName = strings.TrimSpace(a.AccountName)
	a.BankName = strings.TrimSpace(a.BankName)
	a.Bank = strings.TrimSpace(a.Bank)
	a.AccountNo = strings.Join(strings.Fields(a.AccountNo), "")
	if isRequired && (a.AccountName == "" || a.BankName == "" || a.Bank == "" || a.AccountNo == "") {
		return errors.New("请补全收款人姓名、所属银行、开户行和银行卡号")
	}
	if utf8.RuneCountInString(a.AccountName) > 100 || utf8.RuneCountInString(a.BankName) > 100 || utf8.RuneCountInString(a.Bank) > 200 {
		return errors.New("收款人姓名、所属银行或开户行过长")
	}
	if a.AccountNo != "" && !accountDigits.MatchString(a.AccountNo) {
		return errors.New("银行卡号应为 6 至 32 位数字")
	}
	return nil
}

func readAccount(ctx context.Context, scope string, id uint) (*oa.ReceivingAccount, error) {
	var row receivingAccountRow
	err := accountDB(ctx).Where("scope_type = ? AND subject_id = ?", scope, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("读取收款账户失败")
	}
	return &row.ReceivingAccount, nil
}

func saveAccount(ctx context.Context, scope string, id uint, a *oa.ReceivingAccount) error {
	row := receivingAccountRow{ScopeType: scope, SubjectID: id, ReceivingAccount: *a}
	if err := accountDB(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
		return errors.New("保存收款账户失败")
	}
	return nil
}

func MyReceivingAccount(ctx context.Context, userID uint) (*oa.ReceivingAccount, error) {
	if userID == 0 {
		return nil, errors.New("请先登录")
	}
	return readAccount(ctx, "PROFILE", userID)
}

func SaveMyReceivingAccount(ctx context.Context, userID uint, a *oa.ReceivingAccount) error {
	if userID == 0 {
		return errors.New("请先登录")
	}
	if err := validateAccount(a, true); err != nil {
		return err
	}
	return saveAccount(ctx, "PROFILE", userID, a)
}

func saveExpenseAccount(ctx context.Context, id uint, a *oa.ReceivingAccount) error {
	if a == nil {
		return nil
	}
	if err := validateAccount(a, false); err != nil {
		return err
	}
	if a.AccountName == "" && a.BankName == "" && a.Bank == "" && a.AccountNo == "" {
		return deleteExpenseAccount(ctx, id)
	}
	return saveAccount(ctx, "EXPENSE", id, a)
}

func deleteExpenseAccount(ctx context.Context, id uint) error {
	return accountDB(ctx).Where("scope_type = ? AND subject_id = ?", "EXPENSE", id).Delete(&receivingAccountRow{}).Error
}

func filterSubmittedAccount(ctx context.Context, instance *appr.ApprovalInstance, actor uint, a *oa.ReceivingAccount) error {
	if a == nil || instance.SubmitterID == actor {
		return nil
	}
	if instance.ApprovalStatus == oa.ApprovalStatusApproved {
		isCashier, err := IsOACashier(ctx, actor)
		if err != nil || isCashier {
			return err
		}
	}
	var count int64
	err := repository.DBFrom(ctx).Model(&appr.ApprovalTask{}).
		Joins("JOIN approval_node n ON n.id = approval_task.node_id AND n.flow_version_id = ?", instance.FlowVersionID).
		Where("approval_task.instance_id = ? AND approval_task.approver_id = ? AND approval_task.type <> 'CC' AND approval_task.status <> 'REVOKED' AND (n.name = ? OR n.name LIKE ?)", instance.ID, actor, "财务复核", "%出纳%").Count(&count).Error
	if err != nil {
		return err
	}
	if count == 0 {
		a.IsMasked = true
		a.AccountNo = "**** " + a.AccountNo[max(0, len(a.AccountNo)-4):]
	}
	return nil
}
