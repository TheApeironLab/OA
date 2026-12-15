package service

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm/clause"

	m "qzt-go-server/internal/model/approval"
	hrm "qzt-go-server/internal/model/hrm"
	"qzt-go-server/internal/repository"
	apprrepo "qzt-go-server/internal/repository/approval"
)

const applicantDepartment = "applicant_department_id"

// 同一实例使用提交时的路径。条件节点只参与选路，不产生待办。
func (s *ApprovalService) leaveRoute(ctx context.Context, inst *m.ApprovalInstance, start uint, rule string) ([]m.RouteStep, error) {
	db := repository.DBFrom(ctx)
	var leave hrm.HrmLeave
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&leave, inst.ResourceID).Error; err != nil {
		return nil, errors.New("请假单不存在或不可用")
	}
	if leave.Status == hrm.LeaveStatusApproved || leave.ApprovalStatus == m.StatusApproving || leave.ApprovalStatus == m.StatusApproved {
		return nil, errors.New("请假单已提交或已通过")
	}
	var employee hrm.HrmEmployee
	if err := db.First(&employee, leave.EmployeeID).Error; err != nil {
		return nil, errors.New("请假人档案不存在")
	}
	var dept hrm.HrmDepartment
	if employee.DepartmentID == 0 || db.Where("status = 1").First(&dept, employee.DepartmentID).Error != nil {
		return nil, errors.New("请先为请假人设置有效的所属部门")
	}
	var data map[string]any
	if err := apprrepo.ScanBusinessRow(ctx, "hrm_leave", inst.ResourceID, &data); err != nil {
		return nil, err
	}
	data[applicantDepartment] = dept.ID
	route := []m.RouteStep{{NodeID: start}}
	visited := map[uint]bool{start: true}
	seen := make(map[uint]bool)
	for id := start; ; {
		node, err := s.nextDesignNode(ctx, inst, id, data)
		if err != nil {
			return nil, err
		}
		if visited[node.ID] {
			return nil, errors.New("请假审批路径存在循环")
		}
		id = node.ID
		visited[id] = true
		switch node.NodeType {
		case m.NodeTypeCondition, m.NodeTypeDefault:
			continue
		case m.NodeTypeEnd:
			if len(route) == 1 {
				return nil, errors.New("请假审批路径至少需要一个审批人")
			}
			return append(route, m.RouteStep{NodeID: id}), nil
		case m.NodeTypeApprover:
			ids, err := s.leaveApprovers(ctx, node, &employee, &dept)
			if err != nil {
				return nil, err
			}
			isRepeated, err := skipRepeatedApprover(rule, seen, ids, node.Name)
			if err != nil {
				return nil, err
			}
			if isRepeated {
				continue
			}
			route = append(route, m.RouteStep{NodeID: id, Approvers: ids})
		default:
			return nil, errors.New("请假审批节点类型不支持")
		}
	}
}

func skipRepeatedApprover(rule string, seen map[uint]bool, ids []uint, name string) (bool, error) {
	if rule != m.DupRuleFirstOnly {
		return false, nil
	}
	if len(ids) != 1 {
		return false, fmt.Errorf("「%s」须选择一人，或关闭「重复审批人仅审一次」", name)
	}
	if seen[ids[0]] {
		return true, nil
	}
	seen[ids[0]] = true
	return false, nil
}

func (s *ApprovalService) leaveApprovers(ctx context.Context, node *m.ApprovalNode, employee *hrm.HrmEmployee, dept *hrm.HrmDepartment) ([]uint, error) {
	cfg, err := s.approverRepo.GetByNodeID(ctx, node.ID)
	if err != nil {
		return nil, fmt.Errorf("请配置「%s」审批人", node.Name)
	}
	var ids []uint
	switch cfg.ApproverType {
	case m.ApproverTypeDeptHead, m.ApproverTypeLegacyDeptLeader:
		if dept.Leader == nil || *dept.Leader == 0 {
			return nil, fmt.Errorf("「%s」未设置部门负责人，请联系管理员", dept.Name)
		}
		ids = []uint{*dept.Leader}
	case m.ApproverTypeSuperior:
		if employee.UserID != nil {
			ids, err = s.resolveSuperior(ctx, *employee.UserID)
		}
	case m.ApproverTypeMember, m.ApproverTypeLegacyUser:
		ids = parseUintArray(cfg.ApproverList)
	default:
		return nil, fmt.Errorf("「%s」请选择指定成员、部门负责人或直属上级", node.Name)
	}
	if err != nil || len(ids) == 0 {
		return nil, fmt.Errorf("请为「%s」配置有效审批人", node.Name)
	}
	return ids, s.checkRouteUsers(ctx, node.Name, ids)
}

func (s *ApprovalService) checkRouteUsers(ctx context.Context, name string, ids []uint) error {
	for _, id := range ids {
		person, err := s.userRepo.GetForAuthentication(ctx, id)
		if err != nil || person.Status != 1 {
			return fmt.Errorf("「%s」审批人不存在或已停用", name)
		}
	}
	return nil
}

func (s *ApprovalService) taskApprovers(ctx context.Context, node *m.ApprovalNode, inst *m.ApprovalInstance) ([]uint, error) {
	if len(inst.RouteSnapshot) == 0 {
		return s.resolveApprovers(ctx, node, inst.SubmitterID)
	}
	for _, step := range inst.RouteSnapshot {
		if step.NodeID == node.ID && len(step.Approvers) > 0 {
			return step.Approvers, s.checkRouteUsers(ctx, node.Name, step.Approvers)
		}
	}
	return nil, errors.New("审批节点不在本次提交路径中")
}
