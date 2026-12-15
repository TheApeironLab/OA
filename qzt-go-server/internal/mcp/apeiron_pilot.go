package mcp

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	apprmodel "qzt-go-server/internal/model/approval"
	oamodel "qzt-go-server/internal/model/oa"
	apprsvc "qzt-go-server/internal/module/approval/service"
	oasvc "qzt-go-server/internal/module/oa/service"
)

func configureApeironPilot(s *server.MCPServer) {
	for name := range s.ListTools() {
		switch name {
		case "oa_expense_list", "oa_expense_get", "oa_expense_update", "approval_initiated_list", "approval_processed_list", "oa_expense_create", "approval_todo_list", "approval_approve", "approval_reject":
		default:
			s.DeleteTools(name)
		}
	}
	registerOfficeWorkflow(s)
	s.AddTool(mcp.NewTool("oa_expense_submit",
		mcp.WithDescription("将当前用户的报销单提交给系统配置的审批人"),
		mcp.WithNumber("expense_id", mcp.Required(), mcp.Description("报销单 ID")),
		mcp.WithString("comment", mcp.Description("提交说明")),
	), submitOwnExpense)
}

func submitOwnExpense(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	rawID := req.GetFloat("expense_id", 0)
	id := uint(rawID)
	if id == 0 || float64(id) != rawID {
		return resultError("报销单 ID 必须是正整数")
	}
	userID := userIDFromContext(ctx)
	detail, err := oasvc.NewExpenseService().GetByID(ctx, id)
	if err != nil || detail.Expense.ApplicantID != userID {
		return resultError("报销单不存在或当前用户无权提交")
	}
	if !oamodel.CanEditApproval(detail.Expense.ApprovalStatus) {
		return resultError("当前报销状态不支持提交")
	}
	instance, err := apprsvc.NewApprovalService().Push(ctx, &apprsvc.PushRequest{
		FormType:   apprmodel.FormTypeExpense,
		ResourceID: id,
		Comment:    req.GetString("comment", ""),
	}, userID)
	if err != nil {
		return resultError(err.Error())
	}
	return resultText(instance)
}
