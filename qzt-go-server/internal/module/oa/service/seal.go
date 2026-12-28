package service

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm/clause"

	apprmodel "qzt-go-server/internal/model/approval"
	oamodel "qzt-go-server/internal/model/oa"
	"qzt-go-server/internal/pkg/numbergen"
	apprrepo "qzt-go-server/internal/repository/approval"
	"qzt-go-server/internal/repository"
	oarepo "qzt-go-server/internal/repository/oa"
)

// seal.go OA 印章 service。

// SealService 印章台账 service。
type SealService struct {
	repo *oarepo.SealRepo
}

func NewSealService() *SealService { return &SealService{repo: oarepo.NewSealRepo()} }

// CreateSealRequest 新建印章请求。
type CreateSealRequest struct {
	Name     string `json:"name" binding:"required"`
	Type     string `json:"type"`
	KeeperID *uint  `json:"keeper_id"`
	Status   int8   `json:"status"`
	Remark   string `json:"remark"`
}

// Create 新建印章(type 缺省 OFFICIAL,status 缺省 1 启用)。
func (s *SealService) Create(ctx context.Context, req *CreateSealRequest, operatorID uint) (*oamodel.OaSeal, error) {
	if err := requireSealManager(ctx, operatorID); err != nil {
		return nil, err
	}
	seal := &oamodel.OaSeal{
		Name:     req.Name,
		Type:     req.Type,
		KeeperID: req.KeeperID,
		Status:   req.Status,
		Remark:   req.Remark,
	}
	if seal.Type == "" {
		seal.Type = "OFFICIAL"
	}
	if seal.Status == 0 {
		seal.Status = 1
	}
	if err := s.repo.Create(ctx, seal); err != nil {
		return nil, err
	}
	return seal, nil
}

// List 印章列表(名称/类型/状态筛选)。
func (s *SealService) List(ctx context.Context, page, pageSize int, name, sealType, status string) ([]oamodel.OaSeal, int64, error) {
	return s.repo.PageList(ctx, page, pageSize, name, sealType, status)
}

// GetByID 印章详情。
func (s *SealService) GetByID(ctx context.Context, id uint) (*oamodel.OaSeal, error) {
	seal, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, errors.New("印章不存在")
	}
	return seal, nil
}

// UpdateSealRequest 编辑印章请求。
type UpdateSealRequest struct {
	Name     string `json:"name" binding:"required"`
	Type     string `json:"type"`
	KeeperID *uint  `json:"keeper_id"`
	Status   int8   `json:"status"`
	Remark   string `json:"remark"`
}

// Update 编辑印章。
func (s *SealService) Update(ctx context.Context, id uint, req *UpdateSealRequest, operatorID uint) error {
	return s.changeRegistry(ctx, id, operatorID, func(ctx context.Context, seal *oamodel.OaSeal) error {
		seal.Name = req.Name
		seal.Type = req.Type
		seal.KeeperID = req.KeeperID
		seal.Status = req.Status
		seal.Remark = req.Remark
		return s.repo.Update(ctx, seal)
	})
}

func (s *SealService) Delete(ctx context.Context, id, operatorID uint) error {
	return s.changeRegistry(ctx, id, operatorID, func(ctx context.Context, seal *oamodel.OaSeal) error { return s.repo.Delete(ctx, seal.ID) })
}

func (s *SealService) changeRegistry(ctx context.Context, id, operatorID uint, change func(context.Context, *oamodel.OaSeal) error) error {
	if err := requireSealManager(ctx, operatorID); err != nil {
		return err
	}
	return repository.Transaction(ctx, func(ctx context.Context) error {
		db := repository.DBFrom(ctx)
		var seal oamodel.OaSeal
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&seal, id).Error; err != nil {
			return err
		}
		var count int64
		if err := db.Model(&oamodel.OaSealApplication{}).Joins("JOIN oa_seal_workflow w ON w.application_id=oa_seal_application.id").Where("seal_id=? AND approval_status IN ? AND w.completed_at IS NULL", id, []string{"APPROVING", "APPROVED"}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("印章有关联的在审或待用印申请，办结后再修改台账")
		}
		return change(ctx, &seal)
	})
}

func requireSealManager(ctx context.Context, userID uint) error {
	var count int64
	err := repository.DBFrom(ctx).Table("sys_user_role ur").Joins("JOIN sys_role r ON r.id=ur.sys_role_id").Where("ur.sys_user_id=? AND r.status=1 AND r.deleted_at IS NULL AND r.code IN ?", userID, []string{"oa_seal_admin", "super_admin"}).Count(&count).Error
	if err != nil {
		return err
	}
	if count == 0 {
		return errors.New("仅印章台账管理员可维护印章")
	}
	return nil
}

// SealApplicationService 用印申请 service。
type SealApplicationService struct {
	repo     *oarepo.SealApplicationRepo
	sealRepo *oarepo.SealRepo
}

func NewSealApplicationService() *SealApplicationService {
	return &SealApplicationService{
		repo:     oarepo.NewSealApplicationRepo(),
		sealRepo: oarepo.NewSealRepo(),
	}
}

// CreateSealApplicationRequest 新建用印申请请求。
type CreateSealApplicationRequest struct {
	Scope        string `json:"scope"`
	Title        string `json:"title" binding:"required"`
	ApplicantID  uint   `json:"applicant_id"`
	DeptID       *uint  `json:"dept_id"`
	SealID       uint   `json:"seal_id" binding:"required"`
	Reason       string `json:"reason" binding:"required"`
	DocumentName string `json:"document_name"`
	Copies       int    `json:"copies"`
	SealDate     string `json:"seal_date" binding:"required"`
}

// Create 新建用印申请(编号自动生成,审批状态 NONE 待提审)。
func (s *SealApplicationService) Create(ctx context.Context, req *CreateSealApplicationRequest, userID uint) (*oamodel.OaSealApplication, error) {
	if userID == 0 || (req.ApplicantID != 0 && req.ApplicantID != userID) {
		return nil, errors.New("仅可为本人建单")
	}
	if err := validateSealApplication(ctx, req.Scope, req.SealID); err != nil {
		return nil, err
	}
	if req.Copies == 0 {
		req.Copies = 1
	}
	if req.Copies < 1 || strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Reason) == "" {
		return nil, errors.New("请填写标题、用印事由和正数份数")
	}
	no, err := numbergen.Generate(ctx, "seal")
	if err != nil {
		return nil, err
	}
	sealDate, err := parseDateTimeField(req.SealDate)
	if err != nil {
		return nil, errors.New("用印日期格式错误")
	}

	app := &oamodel.OaSealApplication{
		ApplicationNo:  no,
		Title:          req.Title,
		Workflow:       &oamodel.SealWorkflow{Scope: req.Scope},
		ApplicantID:    userID,
		DeptID:         req.DeptID,
		SealID:         req.SealID,
		Reason:         req.Reason,
		DocumentName:   req.DocumentName,
		Copies:         req.Copies,
		SealDate:       sealDate,
		ApprovalStatus: oamodel.ApprovalStatusNone,
	}
	if err := repository.Transaction(ctx, func(ctx context.Context) error { return s.repo.Create(ctx, app) }); err != nil {
		return nil, err
	}
	return app, nil
}

// List 用印申请列表(单号/标题/审批状态/申请人筛选)。
func (s *SealApplicationService) List(ctx context.Context, page, pageSize int, applicationNo, title, approvalStatus string, applicantID, userID uint, pendingKeeper ...bool) ([]oamodel.OaSealApplication, int64, error) {
	rows, total, err := s.repo.PageList(ctx, page, pageSize, applicationNo, title, approvalStatus, applicantID, userID, len(pendingKeeper) > 0 && pendingKeeper[0])
	if err != nil {
		return nil, 0, err
	}
	targets := make(map[uint]*uint, len(rows))
	for i := range rows {
		targets[rows[i].ID] = &rows[i].ApprovalInstanceID
	}
	err = apprrepo.AttachLatestIDs(ctx, apprmodel.FormTypeSeal, targets, userID)
	return rows, total, err
}

// GetByID 用印申请详情。
func (s *SealApplicationService) GetByID(ctx context.Context, id, userID uint) (*oamodel.OaSealApplication, error) {
	var app oamodel.OaSealApplication
	if err := oarepo.VisibleSealApplications(repository.DBFrom(ctx), userID).Preload("Workflow").First(&app, id).Error; err != nil {
		return nil, errors.New("用印申请不存在或无权查看")
	}
	return &app, nil
}

// UpdateSealApplicationRequest 编辑用印申请请求。
type UpdateSealApplicationRequest struct {
	Scope        string `json:"scope"`
	Title        string `json:"title" binding:"required"`
	DeptID       *uint  `json:"dept_id"`
	SealID       uint   `json:"seal_id" binding:"required"`
	Reason       string `json:"reason" binding:"required"`
	DocumentName string `json:"document_name"`
	Copies       int    `json:"copies"`
	SealDate     string `json:"seal_date"`
}

// Update 编辑用印申请(仅未提交或已驳回可编辑)。
func (s *SealApplicationService) Update(ctx context.Context, id uint, req *UpdateSealApplicationRequest, userID uint) error {
	return repository.Transaction(ctx, func(ctx context.Context) error {
		app, err := editableSealApplication(ctx, id, userID)
		if err != nil {
			return err
		}
		if err := validateSealApplication(ctx, req.Scope, req.SealID); err != nil {
			return err
		}
		if req.Copies < 1 || strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Reason) == "" {
			return errors.New("请填写标题、用印事由和正数份数")
		}
		app.Title = req.Title
		app.DeptID = req.DeptID
		app.SealID = req.SealID
		app.Reason = req.Reason
		app.DocumentName = req.DocumentName
		app.Copies = req.Copies
		if req.SealDate != "" {
			t, err := parseDateTimeField(req.SealDate)
			if err != nil {
				return errors.New("用印日期格式错误")
			}
			app.SealDate = t
		}
		if app.Workflow == nil {
			if err := repository.DBFrom(ctx).Create(&oamodel.SealWorkflow{ApplicationID: id, Scope: req.Scope}).Error; err != nil {
				return err
			}
		} else if app.Workflow.Scope != req.Scope {
			if err := repository.DBFrom(ctx).Model(app.Workflow).Update("scope", req.Scope).Error; err != nil {
				return err
			}
		}
		return s.repo.Update(ctx, app)
	})
}

func (s *SealApplicationService) Delete(ctx context.Context, id, userID uint) error {
	return repository.Transaction(ctx, func(ctx context.Context) error {
		app, err := editableSealApplication(ctx, id, userID)
		if err != nil {
			return err
		}
		if app.ApprovalStatus != oamodel.ApprovalStatusNone {
			return errors.New("仅未提交审批的申请可删除")
		}
		return s.repo.Delete(ctx, id)
	})
}
