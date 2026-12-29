package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	oamodel "qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/repository"
)

const MaxSealDocumentBytes = 8 << 20

func isValidSealScope(scope string) bool {
	return scope == oamodel.GeneralSealScope || scope == oamodel.ContractSealScope
}

func validateSealApplication(ctx context.Context, scope string, sealID uint) error {
	if !isValidSealScope(scope) {
		return errors.New("请选择普通非合同文件或合同文件")
	}
	var seal oamodel.OaSeal
	if err := repository.DBFrom(ctx).First(&seal, sealID).Error; err != nil {
		return errors.New("印章不存在")
	}
	if seal.Type != "OFFICIAL" || seal.Status != 1 {
		return errors.New("请选择已启用的公章")
	}
	return nil
}

func editableSealApplication(ctx context.Context, id, userID uint) (*oamodel.OaSealApplication, error) {
	var a oamodel.OaSealApplication
	if err := repository.DBFrom(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Workflow").First(&a, id).Error; err != nil {
		return nil, err
	}
	if userID == 0 || a.ApplicantID != userID {
		return nil, errors.New("仅申请人可修改或提交此单")
	}
	if !oamodel.CanEditApproval(a.ApprovalStatus) {
		return nil, errors.New("审批中或已批准的用印申请和定稿已锁定")
	}
	return &a, nil
}

// ValidateSealSubmission runs inside the approval transaction. Every draft write takes the same application row lock.
func ValidateSealSubmission(ctx context.Context, id, userID uint) error {
	a, err := editableSealApplication(ctx, id, userID)
	if err != nil {
		return err
	}
	if a.Workflow == nil || !isValidSealScope(a.Workflow.Scope) {
		return errors.New("请先编辑申请并选择文件类别")
	}
	if a.Workflow.Version == 0 || a.Workflow.SHA256 == "" {
		return errors.New("请先上传待用印的定稿文件")
	}
	if a.Copies < 1 || strings.TrimSpace(a.Reason) == "" || strings.TrimSpace(a.Title) == "" {
		return errors.New("请补全用印事由、标题和申请份数")
	}
	var seal oamodel.OaSeal
	if err := repository.DBFrom(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&seal, a.SealID).Error; err != nil {
		return err
	}
	if seal.Type != "OFFICIAL" || seal.Status != 1 || seal.KeeperID == nil || *seal.KeeperID == 0 {
		return errors.New("印章须为已启用的公章，并指定保管人")
	}
	var active int64
	if err := repository.DBFrom(ctx).Table("sys_user").Where("id=? AND status=1 AND deleted_at IS NULL", *seal.KeeperID).Count(&active).Error; err != nil {
		return err
	}
	if active == 0 {
		return errors.New("请为公章指定有效的保管人账号")
	}
	return nil
}

func BindSealApproval(ctx context.Context, id, instanceID uint) error {
	var a oamodel.OaSealApplication
	db := repository.DBFrom(ctx)
	if err := db.Preload("Workflow").First(&a, id).Error; err != nil {
		return err
	}
	if a.Workflow == nil || a.Workflow.Version == 0 {
		return errors.New("找不到本次送审定稿")
	}
	var seal oamodel.OaSeal
	if err := db.First(&seal, a.SealID).Error; err != nil {
		return err
	}
	return db.Create(&oamodel.SealSubmission{InstanceID: instanceID, ApplicationID: id, Version: a.Workflow.Version, SealID: a.SealID, SealName: seal.Name, Copies: a.Copies, Title: a.Title, Reason: a.Reason, DocumentName: a.DocumentName}).Error
}

func (s *SealApplicationService) UploadDocument(ctx context.Context, id, userID uint, fileName string, content []byte) (*oamodel.SealDocument, error) {
	if len(content) == 0 || len(content) > MaxSealDocumentBytes {
		return nil, errors.New("定稿不能为空，单个文件最多 8 MiB")
	}
	name := strings.TrimSpace(fileName)
	if name == "" || name == "." || name == ".." || name != filepath.Base(name) || strings.ContainsAny(name, "\\\r\n\x00") || utf8.RuneCountInString(name) > 200 {
		return nil, errors.New("定稿文件名无效或超过 200 字")
	}
	var doc oamodel.SealDocument
	err := repository.Transaction(ctx, func(ctx context.Context) error {
		a, err := editableSealApplication(ctx, id, userID)
		if err != nil {
			return err
		}
		w := a.Workflow
		if w == nil || !isValidSealScope(w.Scope) {
			return errors.New("请先编辑申请并选择文件类别")
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(content))
		db := repository.DBFrom(ctx)
		if w.Version > 0 && w.SHA256 == hash && w.FileName == name {
			return db.Omit("Content").Where("application_id=? AND version=?", id, w.Version).First(&doc).Error
		}
		doc = oamodel.SealDocument{ApplicationID: id, Version: w.Version + 1, FileName: name, SHA256: hash, Content: content, UploadedBy: userID}
		if err := db.Create(&doc).Error; err != nil {
			return err
		}
		return db.Model(w).Updates(map[string]any{"version": doc.Version, "sha256": hash, "file_name": name}).Error
	})
	return &doc, err
}

func (s *SealApplicationService) DownloadDocument(ctx context.Context, id, version, userID uint) (*oamodel.SealDocument, error) {
	if version == 0 || userID == 0 {
		return nil, errors.New("定稿版本或账号无效")
	}
	db := repository.DBFrom(ctx)
	var a oamodel.OaSealApplication
	if err := db.Preload("Workflow").First(&a, id).Error; err != nil {
		return nil, err
	}
	if a.Workflow == nil || version > a.Workflow.Version {
		return nil, errors.New("定稿版本不存在")
	}
	if a.ApplicantID != userID {
		var count int64
		query := sealSubmissionAccess(db, id, userID).Where("sub.version=?", version)
		if err := query.Count(&count).Error; err != nil {
			return nil, err
		}
		if count == 0 {
			return nil, errors.New("无权读取此定稿版本")
		}
	}
	var doc oamodel.SealDocument
	if err := db.Where("application_id=? AND version=?", id, version).First(&doc).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

type CompleteSealRequest struct {
	ActualCopies int    `json:"actual_copies" binding:"required"`
	Version      uint   `json:"version" binding:"required"`
	SHA256       string `json:"sha256" binding:"required"`
}

func (s *SealApplicationService) Complete(ctx context.Context, id, userID uint, req *CompleteSealRequest) error {
	return repository.Transaction(ctx, func(ctx context.Context) error {
		db := repository.DBFrom(ctx)
		var a oamodel.OaSealApplication
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Workflow").First(&a, id).Error; err != nil {
			return err
		}
		w := a.Workflow
		if a.ApprovalStatus != oamodel.ApprovalStatusApproved || w == nil || !isValidSealScope(w.Scope) || w.Version == 0 {
			return errors.New("仅可办理已批准且有关联定稿的公章申请")
		}
		if req.Version != w.Version || req.SHA256 != w.SHA256 || req.ActualCopies < 1 || req.ActualCopies > a.Copies {
			return errors.New("请核对定稿版本与实际用印份数，份数不得超过已批准数量")
		}
		if w.CompletedAt != nil {
			if w.CompletedBy == userID && w.ActualCopies == req.ActualCopies {
				return nil
			}
			return errors.New("已办结的用印记录不可修改")
		}
		var seal oamodel.OaSeal
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&seal, a.SealID).Error; err != nil {
			return err
		}
		if seal.Type != "OFFICIAL" || seal.Status != 1 || seal.KeeperID == nil || *seal.KeeperID != userID || userID == 0 {
			return errors.New("仅指定的公章保管人可登记实际用印")
		}
		var approved int64
		if err := db.Table("oa_seal_submission sub").Joins("JOIN approval_instance i ON i.id=sub.instance_id AND i.type='SEAL' AND i.resource_id=sub.application_id AND i.deleted_at IS NULL").Where("sub.application_id=? AND sub.version=? AND sub.copies=? AND sub.seal_id=? AND i.approval_status='APPROVED'", id, w.Version, a.Copies, a.SealID).Count(&approved).Error; err != nil {
			return err
		}
		if approved == 0 {
			return errors.New("当前定稿版本没有对应的批准记录")
		}
		return db.Model(w).Updates(map[string]any{"completed_by": userID, "completed_at": time.Now(), "actual_copies": req.ActualCopies}).Error
	})
}

// A past reviewer may retrieve the exact submission they approved, including after a replacement has been uploaded.
func sealSubmissionAccess(db *gorm.DB, id, userID uint) *gorm.DB {
	return db.Table("oa_seal_submission sub").Joins("JOIN oa_seal_application a ON a.id=sub.application_id AND a.deleted_at IS NULL").
		Joins("JOIN approval_instance i ON i.id=sub.instance_id AND i.type='SEAL' AND i.resource_id=a.id AND i.deleted_at IS NULL").
		Joins("LEFT JOIN oa_seal_workflow w ON w.application_id=a.id").
		Where("sub.application_id=?", id).Where(`(a.applicant_id=? OR
    EXISTS(SELECT 1 FROM approval_task t WHERE t.instance_id=i.id AND t.approver_id=? AND t.deleted_at IS NULL) OR
    (i.approval_status='APPROVED' AND w.version=sub.version AND (
     w.completed_by=? OR EXISTS(SELECT 1 FROM oa_seal s WHERE s.id=a.seal_id AND s.keeper_id=? AND s.deleted_at IS NULL))))`, userID, userID, userID, userID)
}

type SealSubmissionView struct {
	oamodel.SealSubmission
	ApplicationNo string `json:"application_no"`
	FileName      string `json:"file_name"`
	SHA256        string `json:"sha256" gorm:"column:sha256"`
}

func (s *SealApplicationService) Submission(ctx context.Context, id, instanceID, userID uint) (*SealSubmissionView, error) {
	if id == 0 || instanceID == 0 || userID == 0 {
		return nil, errors.New("申请、审批实例或账号无效")
	}
	var view SealSubmissionView
	result := sealSubmissionAccess(repository.DBFrom(ctx), id, userID).Joins("JOIN oa_seal_document d ON d.application_id=sub.application_id AND d.version=sub.version").Where("sub.instance_id=?", instanceID).Select("sub.*, a.application_no, d.file_name, d.sha256").Scan(&view)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, errors.New("本次审批没有可查看的用印定稿")
	}
	return &view, nil
}
