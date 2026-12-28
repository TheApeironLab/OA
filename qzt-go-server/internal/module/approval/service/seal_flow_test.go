package service

import (
	"reflect"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"qzt-go-server/internal/app"
	"qzt-go-server/internal/model"
	m "qzt-go-server/internal/model/approval"
	"qzt-go-server/internal/model/hrm"
)

func TestSealFlowDesignAndPreview(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	must(err)
	conn, err := db.DB()
	must(err)
	conn.SetMaxOpenConns(1)
	prev := app.DB
	app.DB = db
	t.Cleanup(func() { app.DB = prev; conn.Close() })
	must(db.AutoMigrate(&model.SysUser{}, &model.SysRole{}, &hrm.HrmDepartment{},
		&m.ApprovalFlow{}, &m.ApprovalFlowVersion{}, &m.ApprovalNode{}, &m.ApprovalNodeApprover{}, &m.ApprovalNodeLink{}))
	leader := uint(2)
	dept := hrm.HrmDepartment{Name: "研发部", Leader: &leader, Status: 1}
	must(db.Create(&dept).Error)
	must(db.Create(&[]model.SysUser{
		{ID: 1, Username: "applicant", DeptID: &dept.ID},
		{ID: leader, Username: "head"},
		{ID: 3, Username: "manager"},
	}).Error)
	flow := m.ApprovalFlow{Name: "用印审批", FormType: m.FormTypeSeal, Enable: 1}
	must(db.Create(&flow).Error)
	design, err := OfficeTemplate(m.FormTypeSeal)
	must(err)
	if len(design.Approvers) != 2 || design.Approvers[0].ApproverType != m.ApproverTypeDeptHead {
		t.Fatalf("用印模板应为两级，首级为部门负责人: %+v", design.Approvers)
	}
	ctx := t.Context()
	flows, approvals := NewFlowService(), NewApprovalService()
	must(flows.SaveDesign(ctx, flow.ID, design))
	if _, err := approvals.OfficePreview(ctx, flow.FormType, 1); err == nil || !strings.Contains(err.Error(), "总经理") {
		t.Fatalf("未配置总经理时应阻止提交: %v", err)
	}
	design.Approvers[1].ApproverList = "[3]"
	must(flows.SaveDesign(ctx, flow.ID, design))
	steps, err := approvals.OfficePreview(ctx, flow.FormType, 1)
	must(err)
	want := []OfficeStep{{Name: "部门负责人", People: []string{"head"}}, {Name: "总经理", People: []string{"manager"}}}
	if !reflect.DeepEqual(steps, want) {
		t.Fatalf("用印审批路径不符: %+v", steps)
	}

	// 管理员可以删除中间节点并重命名剩余审批节点。
	design.Nodes = append(design.Nodes[:1], design.Nodes[2:]...)
	design.Nodes[1].Name = "用印复核"
	design.Approvers = design.Approvers[1:]
	design.Links = design.Links[1:]
	design.Links[0].FromNodeNumber = "start"
	must(flows.SaveDesign(ctx, flow.ID, design))
	steps, err = approvals.OfficePreview(ctx, flow.FormType, 1)
	must(err)
	if len(steps) != 1 || steps[0].Name != "用印复核" {
		t.Fatalf("未按自定义路径审批: %+v", steps)
	}
	design.Links[0].ToNodeNumber = "end"
	if err := flows.SaveDesign(ctx, flow.ID, design); err == nil {
		t.Fatal("用印流程不应允许绕过审批节点")
	}
}
