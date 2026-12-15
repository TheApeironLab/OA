package oa

import (
	"context"

	"gorm.io/gorm"

	oamodel "qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/repository"
)

// seal.go OA 印章 repository。

// SealRepo 印章台账 repo。
type SealRepo struct {
	repository.BaseRepo[oamodel.OaSeal]
}

func NewSealRepo() *SealRepo { return &SealRepo{} }

// PageList 分页列表(名称/类型/状态筛选)。
func (r *SealRepo) PageList(ctx context.Context, page, pageSize int, name, sealType, status string) ([]oamodel.OaSeal, int64, error) {
	var list []oamodel.OaSeal
	q := repository.DBFrom(ctx).Model(&oamodel.OaSeal{})
	if name != "" {
		q = q.Where("name LIKE ?", "%"+name+"%")
	}
	if sealType != "" {
		q = q.Where("type = ?", sealType)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// Update 列清单更新。
func (r *SealRepo) Update(ctx context.Context, m *oamodel.OaSeal) error {
	return r.BaseRepo.Update(ctx, m, "Name", "Type", "KeeperID", "Status", "Remark")
}

// SealApplicationRepo 用印申请 repo。
type SealApplicationRepo struct {
	repository.BaseRepo[oamodel.OaSealApplication]
}

func NewSealApplicationRepo() *SealApplicationRepo { return &SealApplicationRepo{} }

// VisibleSealApplications limits the queue and downloads to the applicant, assigned
// reviewers of the current submission and the keeper handling an approved request.
func VisibleSealApplications(db *gorm.DB, userID uint) *gorm.DB {
	if userID == 0 {
		return db.Model(&oamodel.OaSealApplication{}).Where("1=0")
	}
	return db.Model(&oamodel.OaSealApplication{}).Where(`(
  oa_seal_application.applicant_id = ? OR EXISTS (
   SELECT 1 FROM oa_seal_workflow w WHERE w.application_id=oa_seal_application.id AND w.completed_by=?
  ) OR (oa_seal_application.approval_status='APPROVED' AND EXISTS (
   SELECT 1 FROM oa_seal s WHERE s.id=oa_seal_application.seal_id AND s.deleted_at IS NULL AND s.keeper_id=?
  )) OR (oa_seal_application.approval_status IN ('APPROVING','APPROVED','UNAPPROVED','REVOKED','REJECTED') AND EXISTS (
   SELECT 1 FROM oa_seal_submission sub
   JOIN oa_seal_workflow w ON w.application_id=sub.application_id AND w.version=sub.version
   JOIN approval_task t ON t.instance_id=sub.instance_id AND t.deleted_at IS NULL
   WHERE sub.application_id=oa_seal_application.id AND t.approver_id=?
  ))
 )`, userID, userID, userID, userID)
}

// PageList 分页列表。
func (r *SealApplicationRepo) PageList(ctx context.Context, page, pageSize int, applicationNo, title, approvalStatus string, applicantID, userID uint, pendingKeeper bool) ([]oamodel.OaSealApplication, int64, error) {
	var list []oamodel.OaSealApplication
	q := VisibleSealApplications(repository.DBFrom(ctx), userID)
	if pendingKeeper {
		q = q.Where("approval_status='APPROVED' AND EXISTS(SELECT 1 FROM oa_seal_workflow w JOIN oa_seal s ON s.id=oa_seal_application.seal_id WHERE w.application_id=oa_seal_application.id AND w.version>0 AND w.completed_at IS NULL AND s.keeper_id=? AND s.deleted_at IS NULL)", userID)
	}
	if applicationNo != "" {
		q = q.Where("application_no LIKE ?", "%"+applicationNo+"%")
	}
	if title != "" {
		q = q.Where("title LIKE ?", "%"+title+"%")
	}
	if approvalStatus != "" {
		q = q.Where("approval_status = ?", approvalStatus)
	}
	if applicantID > 0 {
		q = q.Where("applicant_id = ?", applicantID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Preload("Workflow").Order("oa_seal_application.id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// Update 列清单更新。
func (r *SealApplicationRepo) Update(ctx context.Context, m *oamodel.OaSealApplication) error {
	return r.BaseRepo.Update(ctx, m, "Title", "DeptID", "SealID", "Reason", "DocumentName", "Copies", "SealDate")
}
