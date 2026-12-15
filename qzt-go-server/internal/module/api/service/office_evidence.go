package service

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"gorm.io/gorm/clause"
	"qzt-go-server/internal/app"
	"qzt-go-server/internal/model"
	oa "qzt-go-server/internal/model/oa"
	oasvc "qzt-go-server/internal/module/oa/service"
	"qzt-go-server/internal/pkg/storage"
	"qzt-go-server/internal/repository"
)

const EvidenceMaxBytes = 10 << 20
const evidenceFolder = "office-evidence"

func isOfficeEvidence(t string) bool { return t == "EXPENSE" || t == "PAYMENT" }
func reservedEvidenceKey(k string) bool {
	return strings.HasPrefix(strings.ToLower(path.Clean("/"+strings.ReplaceAll(k, "\\", "/"))), "/"+evidenceFolder+"/")
}
func canReadEvidence(ctx context.Context, t string, id, user uint) (bool, error) {
	if t == "EXPENSE" {
		return oasvc.CanViewExpense(ctx, id, user)
	}
	return oasvc.CanViewPayment(ctx, id, user)
}
func lockEditableEvidence(ctx context.Context, t string, id, user uint) error {
	table := "oa_expense"
	if t == "PAYMENT" {
		table = "oa_payment_request"
	} else if t != "EXPENSE" {
		return errors.New("不支持的附件类型")
	}
	var item struct {
		ApplicantID    uint
		ApprovalStatus string
	}
	if err := repository.DBFrom(ctx).Table(table).Clauses(clause.Locking{Strength: "UPDATE"}).Select("applicant_id,approval_status").Where("id=? AND deleted_at IS NULL", id).Take(&item).Error; err != nil {
		return errors.New("单据不存在")
	}
	if user == 0 || item.ApplicantID != user || !oa.CanEditApproval(item.ApprovalStatus) {
		return errors.New("仅申请人可修改草稿或退回单据的附件")
	}
	return nil
}
func SaveEvidenceBytes(ctx context.Context, t string, id, user uint, kind, name string, data []byte) (*model.SysAttachment, error) {
	if len(data) == 0 || len(data) > EvidenceMaxBytes {
		return nil, errors.New("附件须为非空文件，且不超过 10 MB")
	}
	if !isOfficeEvidence(t) {
		return nil, errors.New("不支持的附件类型")
	}
	if t == "PAYMENT" {
		kind = "VOUCHER"
	}
	switch kind {
	case "INVOICE", "PURCHASE_APPROVAL", "SALES_LIST", "VOUCHER":
	default:
		return nil, errors.New("请选择材料类型")
	}
	uploader := app.GetUploader()
	if uploader == nil {
		return nil, errors.New("私有文件存储尚未就绪")
	}
	var saved *storage.UploadedFile
	var item *model.SysAttachment
	err := repository.Transaction(ctx, func(ctx context.Context) error {
		if err := lockEditableEvidence(ctx, t, id, user); err != nil {
			return err
		}
		var err error
		saved, err = uploader.SavePrivateBytes(path.Base(name), data, "", fmt.Sprintf("%s/%s/%d", evidenceFolder, t, id))
		if err != nil {
			return err
		}
		item = &model.SysAttachment{BizType: t, ResourceID: id, UploaderID: user, Kind: kind, FileName: saved.OriginalName, Visibility: storage.VisibilityPrivate, Size: saved.Size, ContentType: saved.ContentType, ObjectKey: saved.RelativePath, URL: saved.RelativePath}
		return repository.NewAttachmentRepo().Create(ctx, item)
	})
	if err != nil {
		if saved != nil {
			_ = uploader.Delete(saved.RelativePath, storage.VisibilityPrivate)
		}
		return nil, err
	}
	return item, nil
}
