package service

import (
	"context"
	"errors"
	"fmt"

	m "qzt-go-server/internal/model/approval"
	oasvc "qzt-go-server/internal/module/oa/service"
	"qzt-go-server/internal/repository"
)

// These are the ordinary workflows offered in the OA workbench. A revision is
// validated before submission so a missing signer cannot silently skip a step.
var officeStages = map[string][]string{
	m.FormTypeExpense:      {"部门负责人", "财务复核", "财务负责人", "总经理"},
	m.FormTypePayment:      {"财务复核", "总经理"},
	m.FormTypePaymentRetry: {"财务总监"},
	m.FormTypeSeal:         {"部门负责人", "总经理"},
}

// 这些流程只在初始化时使用模板，保存和提审时按实际连线校验。
var customSerialForms = map[string]string{
	m.FormTypeExpense: "报销",
	m.FormTypeSeal:    "用印",
}

func isOfficeWorkflow(t string) bool { return len(officeStages[t]) > 0 }

// Previously submitted expense and seal instances keep their original published
// engine behavior. New instances have a submission snapshot before the first step.
func strictOfficeInstance(ctx context.Context, inst *m.ApprovalInstance) bool {
	if !isOfficeWorkflow(inst.Type) {
		return false
	}
	if inst.ID == 0 || inst.Type == m.FormTypePayment || inst.Type == m.FormTypePaymentRetry {
		return true
	}
	table := "oa_expense_submission"
	if inst.Type == m.FormTypeSeal {
		table = "oa_seal_submission"
	}
	var n int64
	err := repository.DBFrom(ctx).Table(table).Where("instance_id=?", inst.ID).Count(&n).Error
	return err != nil || n > 0
}

type OfficeStep struct {
	Name   string   `json:"name"`
	People []string `json:"people"`
}

func (s *ApprovalService) officeApprovers(ctx context.Context, node *m.ApprovalNode, user uint) ([]uint, error) {
	cfg, err := s.approverRepo.GetByNodeID(ctx, node.ID)
	if err != nil {
		return nil, fmt.Errorf("请配置「%s」审批人", node.Name)
	}
	switch cfg.ApproverType {
	case m.ApproverTypeDeptHead, m.ApproverTypeSuperior, m.ApproverTypeMember, m.ApproverTypeLegacyUser, m.ApproverTypeLegacyDeptLeader:
	default:
		return nil, fmt.Errorf("请为「%s」指定人员、直属上级或部门负责人", node.Name)
	}
	ids, err := s.resolveApprovers(ctx, node, user)
	if err != nil || len(ids) != 1 {
		return nil, fmt.Errorf("请为「%s」配置一位审批人", node.Name)
	}
	person, err := s.userRepo.GetForAuthentication(ctx, ids[0])
	if err != nil || person.Status != 1 {
		return nil, fmt.Errorf("「%s」审批人已停用或不存在", node.Name)
	}
	return ids, nil
}
func (s *ApprovalService) officePath(ctx context.Context, t string, vid, user uint) ([]OfficeStep, error) {
	start, err := s.nodeRepo.FindStartNode(ctx, vid, m.TimingCreate)
	if err != nil {
		return nil, errors.New("审批流程缺少开始节点")
	}
	inst := &m.ApprovalInstance{Type: t, FlowVersionID: vid}
	prev := start.ID
	var steps []OfficeStep
	var financeReviewer uint
	stages := officeStages[t]
	if t == m.FormTypePayment {
		nodes, err := s.nodeRepo.ListByVersion(ctx, vid)
		if err != nil {
			return nil, err
		}
		// 已发布的五级设计仍按原节点和财务总监分权要求执行。
		if len(nodes) == 7 {
			stages = []string{"部门负责人", "财务复核", "财务部负责人", "财务总监", "总经理"}
		} else if len(nodes) != len(stages)+2 {
			return nil, errors.New("请款审批请配置财务复核和总经理两个审批节点")
		}
	}
	count := len(stages)
	label, isCustomSerial := customSerialForms[t]
	if isCustomSerial {
		nodes, err := s.nodeRepo.ListByVersion(ctx, vid)
		if err != nil {
			return nil, err
		}
		count = len(nodes) - 2
		if count < 1 {
			return nil, fmt.Errorf("%s至少需要一个审批节点", label)
		}
	}
	for i := 0; i < count; i++ {
		n, err := s.getNextNode(ctx, inst, prev)
		if err != nil {
			return nil, err
		}
		if isCustomSerial {
			if n.NodeType != m.NodeTypeApprover {
				return nil, fmt.Errorf("请将全部%s审批节点串联在开始和结束之间", label)
			}
		} else if n.NodeType != m.NodeTypeApprover || n.Name != stages[i] {
			return nil, fmt.Errorf("请按首期模板配置「%s」审批节点", stages[i])
		}
		ids, err := s.officeApprovers(ctx, n, user)
		if err != nil {
			return nil, err
		}
		if t == m.FormTypePayment {
			if i == count-2 {
				financeReviewer = ids[0]
			}
			if n.Name == "总经理" && financeReviewer == ids[0] {
				return nil, fmt.Errorf("请款的%s和总经理须分别指定审批人", stages[i-1])
			}
		}
		steps = append(steps, OfficeStep{Name: n.Name, People: []string{userDisplayName(ctx, s.userRepo, ids[0])}})
		prev = n.ID
	}
	end, err := s.getNextNode(ctx, inst, prev)
	if err != nil {
		return nil, err
	}
	if end.NodeType != m.NodeTypeEnd {
		return nil, errors.New("审批流程缺少结束节点")
	}
	return steps, nil
}
func (s *ApprovalService) OfficePreview(ctx context.Context, t string, user uint) ([]OfficeStep, error) {
	if !isOfficeWorkflow(t) {
		return nil, errors.New("不支持的办公流程")
	}
	f, err := s.flowRepo.GetEnabledFlow(ctx, t, "")
	if err != nil || f.CurrentVersionID == nil {
		return nil, errors.New("该流程尚未启用，请联系办公管理员")
	}
	return s.officePath(ctx, t, *f.CurrentVersionID, user)
}

// OfficeTemplate is an unassigned draft. The administrator sets actual people
// and publishes a new design version through the existing designer.
func OfficeTemplate(t string) (*SaveDesignRequest, error) {
	if !isOfficeWorkflow(t) {
		return nil, errors.New("不支持的办公流程")
	}
	d := &SaveDesignRequest{Nodes: []NodeDesign{{Number: "start", Name: "开始", NodeType: m.NodeTypeStart, ExecuteTiming: m.TimingCreate}}, Conditions: []ConditionsDesign{}}
	prev := "start"
	for i, name := range officeStages[t] {
		key := fmt.Sprintf("office-%d", i+1)
		who := m.ApproverTypeMember
		if name == "部门负责人" {
			who = m.ApproverTypeDeptHead
		}
		d.Nodes = append(d.Nodes, NodeDesign{Number: key, Name: name, NodeType: m.NodeTypeApprover, Sort: i + 1})
		d.Approvers = append(d.Approvers, ApproversDesign{NodeNumber: key, ApprovalType: "MANUAL", ApproverType: who, ApproverList: "[]", MultiApproverMode: m.MultiModeAll, EmptyApproverAction: "REJECT", SameSubmitterAction: m.SameSubmitterAllow})
		d.Links = append(d.Links, LinkDesign{FromNodeNumber: prev, ToNodeNumber: key})
		prev = key
	}
	d.Nodes = append(d.Nodes, NodeDesign{Number: "end", Name: "结束", NodeType: m.NodeTypeEnd, Sort: len(d.Nodes)})
	d.Links = append(d.Links, LinkDesign{FromNodeNumber: prev, ToNodeNumber: "end"})
	return d, nil
}

func CheckOfficeInstanceAccess(ctx context.Context, id, user uint) error {
	var inst m.ApprovalInstance
	db := repository.DBFrom(ctx)
	if err := db.First(&inst, id).Error; err != nil {
		return err
	}
	if !isOfficeWorkflow(inst.Type) || inst.SubmitterID == user {
		return nil
	}
	if (inst.Type == m.FormTypeExpense || inst.Type == m.FormTypePayment || inst.Type == m.FormTypePaymentRetry) && inst.ApprovalStatus == m.StatusApproved {
		cashier, err := oasvc.IsOACashier(ctx, user)
		if err != nil {
			return err
		}
		if cashier {
			return nil
		}
	}
	var count int64
	err := db.Model(&m.ApprovalTask{}).Where("instance_id=? AND (approver_id=? OR delegator_id=?)", id, user, user).Count(&count).Error
	if err != nil {
		return err
	}
	if count == 0 {
		return errors.New("无权查看该审批实例")
	}
	return nil
}
