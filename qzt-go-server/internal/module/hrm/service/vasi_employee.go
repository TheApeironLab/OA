package service

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm/clause"

	"qzt-go-server/internal/model"
	hrm "qzt-go-server/internal/model/hrm"
	"qzt-go-server/internal/repository"
	"qzt-go-server/pkg/xtime"
)

type PendingVasiAccount struct {
	LeaderID  *uint          `json:"leader_id"`
	ID        uint           `json:"id"`
	Username  string         `json:"username"`
	Nickname  string         `json:"nickname"`
	CreatedAt xtime.DateTime `json:"created_at"`
}

type BindVasiEmployeeRequest struct {
	UserID       uint  `json:"user_id" binding:"required"`
	DepartmentID *uint `json:"department_id"`
	PositionID   *uint `json:"position_id"`
	LeaderID     *uint `json:"leader_id"`
}

type orgAccess struct {
	super       bool
	all         bool
	departments map[uint]bool
}

func (a orgAccess) permits(dept uint) bool { return a.all || a.departments[dept] }

// Use the scope of the role actually granting HR management. A wildcard API
// policy or an unrelated broad role must not grant organization writes.
func employeeOrgAccess(ctx context.Context, operator uint, perms ...string) (orgAccess, error) {
	var access orgAccess
	actor, err := repository.NewUserRepo().GetByID(ctx, operator)
	if err != nil || actor.Status != 1 {
		return access, errors.New("需要有效的人事管理账号")
	}
	ids := []uint{}
	for _, r := range actor.Roles {
		if r.Status != 1 {
			continue
		}
		if r.Code == model.SuperAdminRoleCode {
			return orgAccess{super: true, all: true}, nil
		}
		ids = append(ids, r.ID)
	}
	db := repository.DBFrom(ctx)
	var scopes []int8
	err = db.Table("sys_role r").Select("DISTINCT r.data_scope").
		Joins("JOIN sys_role_menu rm ON rm.sys_role_id=r.id JOIN sys_menu m ON m.id=rm.sys_menu_id").
		Where("r.id IN ? AND m.deleted_at IS NULL AND m.status=1 AND m.permission IN ?", ids, perms).Scan(&scopes).Error
	if err != nil {
		return access, err
	}
	var sub bool
	for _, scope := range scopes {
		switch scope {
		case model.DataScopeAll, 0:
			return orgAccess{all: true}, nil
		case model.DataScopeDept, model.DataScopeDeptAndSub:
			if actor.DeptID != nil {
				if access.departments == nil {
					access.departments = map[uint]bool{*actor.DeptID: true}
				}
				sub = sub || scope == model.DataScopeDeptAndSub
			}
		}
	}
	if len(access.departments) == 0 {
		return access, errors.New("需要具备相应部门范围的员工档案管理权限")
	}
	if sub {
		pending := []uint{*actor.DeptID}
		for len(pending) > 0 {
			var children []uint
			if err := db.Model(&hrm.HrmDepartment{}).Where("parent_id IN ?", pending).Pluck("id", &children).Error; err != nil {
				return access, err
			}
			pending = nil
			for _, id := range children {
				if !access.departments[id] {
					access.departments[id] = true
					pending = append(pending, id)
				}
			}
		}
	}
	return access, nil
}

func (s *EmployeeService) PendingVasiAccounts(ctx context.Context, actor uint, page, size int, keyword string) ([]PendingVasiAccount, int64, error) {
	access, err := employeeOrgAccess(ctx, actor, "hrm:employee:add", "hrm:employee:edit")
	if err != nil {
		return nil, 0, err
	}
	db := repository.DBFrom(ctx)
	q := db.Model(&model.SysUser{}).Where("sys_user.id_source=? AND sys_user.status=1 AND sys_user.id<>1", model.IDSourceVasi).
		Where("NOT EXISTS (SELECT 1 FROM hrm_employee e WHERE e.user_id=sys_user.id AND e.deleted_at IS NULL AND e.status<>?)", hrm.EmployeeStatusLeft)
	username, nickname := "sys_user.username", "sys_user.nickname"
	if repository.VasiDirectoryEnabled() {
		q = q.Joins("JOIN oa_vasi_directory_member vd ON vd.user_id=sys_user.id AND vd.scope_hash=?", repository.VasiDirectoryScope())
		username, nickname = "vd.username", "COALESCE(NULLIF(vd.display_name,''),vd.username)"
	}
	if !access.super {
		q = q.Where("NOT EXISTS (SELECT 1 FROM sys_user_role ur JOIN sys_role r ON r.id=ur.sys_role_id WHERE ur.sys_user_id=sys_user.id AND r.code=? AND r.deleted_at IS NULL)", model.SuperAdminRoleCode)
	}
	if !access.all {
		ids := make([]uint, 0, len(access.departments))
		for id := range access.departments {
			ids = append(ids, id)
		}
		q = q.Where("(sys_user.dept_id IS NULL OR sys_user.dept_id=0 OR sys_user.dept_id IN ?)", ids)
	}
	if k := strings.TrimSpace(keyword); k != "" {
		q = q.Where("("+nickname+" LIKE ? OR "+username+" LIKE ?)", "%"+k+"%", "%"+k+"%")
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return nil, 0, err
	}
	out := []PendingVasiAccount{}
	err = q.Select("sys_user.id," + username + " AS username," + nickname + " AS nickname,sys_user.leader_id,sys_user.created_at").Order("sys_user.id").Limit(size).Offset((page - 1) * size).Scan(&out).Error
	return out, n, err
}

func fillEmployeeLeaders(ctx context.Context, rows []*hrm.HrmEmployee) error {
	ids := []uint{}
	for _, e := range rows {
		if e.UserID != nil {
			ids = append(ids, *e.UserID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var users []model.SysUser
	if err := repository.DBFrom(ctx).Select("id,leader_id").Where("id IN ?", ids).Find(&users).Error; err != nil {
		return err
	}
	leaders := map[uint]*uint{}
	for _, u := range users {
		leaders[u.ID] = u.LeaderID
	}
	for _, e := range rows {
		if e.UserID != nil {
			e.LeaderID = leaders[*e.UserID]
		}
	}
	return nil
}

func (s *EmployeeService) BindVasiAccount(ctx context.Context, id uint, req BindVasiEmployeeRequest, actor uint) (*hrm.HrmEmployee, error) {
	var out *hrm.HrmEmployee
	err := repository.Transaction(ctx, func(ctx context.Context) error {
		emp, err := lockEmployee(ctx, id)
		if err != nil {
			return err
		}
		if emp.Status == hrm.EmployeeStatusLeft {
			return errors.New("请选择在职员工档案")
		}
		if emp.UserID != nil && *emp.UserID != 0 && *emp.UserID != req.UserID {
			return errors.New("该员工档案已绑定其他账号")
		}
		user, err := lockOrgUser(ctx, req.UserID)
		if err != nil {
			return err
		}
		if user.IDSource != model.IDSourceVasi {
			return errors.New("请选择 Vasi 目录账号")
		}
		if err := requireVasiMember(ctx, user); err != nil {
			return err
		}
		// Always verify permission, including idempotent retries.
		access, err := employeeOrgAccess(ctx, actor, "hrm:employee:edit")
		if err != nil {
			return err
		}
		if err := checkOrgTarget(ctx, access, user); err != nil {
			return err
		}
		if !access.permits(emp.DepartmentID) {
			return errors.New("员工不在可管理的部门范围")
		}
		update := UpdateEmployeeRequest{EmpNo: emp.EmpNo, Name: emp.Name, Gender: emp.Gender, Phone: emp.Phone, Email: emp.Email, DepartmentID: emp.DepartmentID, PositionID: emp.PositionID, UserID: &req.UserID, Status: emp.Status, Remark: emp.Remark, LeaderID: req.LeaderID}
		if req.DepartmentID != nil {
			update.DepartmentID = *req.DepartmentID
		}
		if req.PositionID != nil {
			update.PositionID = *req.PositionID
		}
		if err := s.updateLocked(ctx, emp, &update, actor); err != nil {
			return err
		}
		if err := fillEmployeeLeaders(ctx, []*hrm.HrmEmployee{emp}); err != nil {
			return err
		}
		out = emp
		return nil
	})
	return out, err
}

func lockOrgUser(ctx context.Context, id uint) (*model.SysUser, error) {
	var u model.SysUser
	err := repository.DBFrom(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, id).Error
	return &u, repository.NotFoundOr(err, "关联账号不存在")
}

func checkOrgTarget(ctx context.Context, a orgAccess, u *model.SysUser) error {
	if !a.super {
		var n int64
		err := repository.DBFrom(ctx).Model(&model.SysRole{}).Joins("JOIN sys_user_role ur ON ur.sys_role_id=sys_role.id").
			Where("ur.sys_user_id=? AND code=?", u.ID, model.SuperAdminRoleCode).Count(&n).Error
		if err != nil {
			return err
		}
		if u.ID == 1 || n > 0 {
			return errors.New("仅超级管理员可修改管理员账号的组织关系")
		}
	}
	if u.DeptID != nil && *u.DeptID != 0 && !a.permits(*u.DeptID) {
		return errors.New("该账号不在可管理的部门范围")
	}
	return nil
}

func requireVasiMember(ctx context.Context, u *model.SysUser) error {
	if u.Status != 1 {
		return errors.New("关联账号已停用")
	}
	if u.IDSource != model.IDSourceVasi {
		return nil
	}
	ok, err := repository.VasiMemberAllowed(ctx, u)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("该账号不在当前可用的 Vasi 成员目录中")
	}
	return nil
}

func activeAccount(e *hrm.HrmEmployee) uint {
	if e == nil || e.UserID == nil || e.Status == hrm.EmployeeStatusLeft {
		return 0
	}
	return *e.UserID
}

// Account row locks serialize simultaneous bindings, including when the account
// currently has no employee. Locking reads also see commits after the transaction
// began on installations using InnoDB REPEATABLE READ.
func otherActiveBindings(ctx context.Context, account, employee uint) ([]uint, error) {
	var others []uint
	err := repository.DBFrom(ctx).Model(&hrm.HrmEmployee{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id=? AND id<>? AND status<>?", account, employee, hrm.EmployeeStatusLeft).Pluck("id", &others).Error
	return others, err
}

func syncEmployeeAccount(ctx context.Context, before, after *hrm.HrmEmployee, leader *uint, actor uint, permission string) error {
	oldID, newID := activeAccount(before), activeAccount(after)
	if after != nil && after.Status == hrm.EmployeeStatusLeft && after.UserID != nil && *after.UserID != 0 && (before == nil || before.UserID == nil || *before.UserID != *after.UserID) {
		return errors.New("离职档案不支持新增账号关联")
	}
	if newID == 0 && leader != nil && *leader != 0 {
		return errors.New("设置直属主管前请先关联在职员工账号")
	}
	if after != nil && after.UserID != nil && before != nil && before.UserID != nil && *before.UserID != 0 && *after.UserID != 0 && *before.UserID != *after.UserID {
		return errors.New("员工已绑定其他账号，请先核对并解除旧关联")
	}
	if newID == 0 && oldID == 0 {
		return nil
	}
	if oldID == newID && before != nil && after != nil && before.DepartmentID == after.DepartmentID && before.PositionID == after.PositionID && leader == nil {
		// Editing an older linked employee repairs a missing department without
		// overwriting a supervisor maintained in system users.
		current, err := lockOrgUser(ctx, newID)
		if err != nil {
			return err
		}
		if current.DeptID != nil && *current.DeptID == after.DepartmentID {
			return nil
		}
	}
	access, err := employeeOrgAccess(ctx, actor, permission)
	if err != nil {
		return err
	}
	if before != nil && !access.permits(before.DepartmentID) {
		return errors.New("原员工档案不在可管理的部门范围")
	}
	if after != nil && !access.permits(after.DepartmentID) {
		return errors.New("目标部门不在可管理的部门范围")
	}
	if oldID != 0 && oldID != newID {
		u, err := lockOrgUser(ctx, oldID)
		if err != nil {
			return err
		}
		if err := checkOrgTarget(ctx, access, u); err != nil {
			return err
		}
		others, err := otherActiveBindings(ctx, oldID, before.ID)
		if err != nil {
			return err
		}
		if len(others) == 0 && u.DeptID != nil && *u.DeptID == before.DepartmentID {
			// The supervisor may have been maintained separately in system users.
			if err := repository.DBFrom(ctx).Model(u).Update("dept_id", nil).Error; err != nil {
				return err
			}
		}
	}
	if newID == 0 {
		return nil
	}
	user, err := lockOrgUser(ctx, newID)
	if err != nil {
		return err
	}
	if err := checkOrgTarget(ctx, access, user); err != nil {
		return err
	}
	if err := requireVasiMember(ctx, user); err != nil {
		return err
	}
	others, err := otherActiveBindings(ctx, newID, after.ID)
	if err != nil {
		return err
	}
	if len(others) != 0 {
		return errors.New("该账号已关联其他在职员工档案")
	}
	var position hrm.HrmPosition
	if err := repository.DBFrom(ctx).First(&position, "id=? AND department_id=? AND status=1", after.PositionID, after.DepartmentID).Error; err != nil {
		return repository.NotFoundOr(err, "请选择该部门下启用的岗位")
	}
	var dept hrm.HrmDepartment
	if err := repository.DBFrom(ctx).First(&dept, "id=? AND status=1", after.DepartmentID).Error; err != nil {
		return repository.NotFoundOr(err, "目标部门不存在或已停用")
	}
	updates := map[string]any{"dept_id": dept.ID}
	after.LeaderID = user.LeaderID
	if leader != nil {
		if err := repository.ValidateUserLeader(ctx, newID, *leader); err != nil {
			return err
		}
		after.LeaderID = leader
		if *leader == 0 {
			after.LeaderID = nil
		}
		updates["leader_id"] = after.LeaderID
	}
	return repository.DBFrom(ctx).Model(user).Updates(updates).Error
}
