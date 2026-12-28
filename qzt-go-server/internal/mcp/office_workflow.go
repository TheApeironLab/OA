package mcp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	oa "qzt-go-server/internal/model/oa"
	api "qzt-go-server/internal/module/api/service"
	appr "qzt-go-server/internal/module/approval/service"
	svc "qzt-go-server/internal/module/oa/service"
)

type officeCall = mcp.CallToolRequest
type officeResult = *mcp.CallToolResult

// Tools with multiple operations use the permission for the actual HTTP action.
func officeOperationPermission(r officeCall, perm toolPerm) toolPerm {
	switch r.Params.Name {
	case "oa_payment_save", "oa_seal_save":
		if _, ok := r.GetArguments()["id"]; ok {
			perm.method = "PUT"
			perm.path += "/:id"
		}
	case "oa_document_upload":
		if r.GetString("form_type", "") == "SEAL" {
			perm.path = "/oa/seal-applications/:id/documents"
		}
	}
	return perm
}

func officeID(req officeCall, key string) (uint, error) {
	n := req.GetFloat(key, 0)
	if n < 1 || n > 9007199254740991 || float64(uint(n)) != n {
		return 0, fmt.Errorf("%s 必须为正整数", key)
	}
	return uint(n), nil
}
func officeResultOf(v any, err error) (officeResult, error) {
	if err != nil {
		return resultError(err.Error())
	}
	return resultText(v)
}

func registerOfficeWorkflow(s *server.MCPServer) {
	id := mcp.WithNumber("id", mcp.Required(), mcp.Description("业务单据 ID"))
	form := mcp.WithString("form_type", mcp.Required(), mcp.Enum("EXPENSE", "PAYMENT", "PAYMENT_RETRY", "SEAL"))
	s.AddTool(mcp.NewTool("oa_review_snapshot", mcp.WithDescription("查看本人有权审批或发起的该次送审资料，含费用明细、付款依据或用章定稿版本"), form, id, mcp.WithNumber("instance_id", mcp.Required())), func(ctx context.Context, r officeCall) (officeResult, error) {
		id, err := officeID(r, "id")
		if err != nil {
			return resultError(err.Error())
		}
		instance, err := officeID(r, "instance_id")
		if err != nil {
			return resultError(err.Error())
		}
		uid := userIDFromContext(ctx)
		switch r.GetString("form_type", "") {
		case "EXPENSE":
			snapshot, err := svc.ExpenseSubmissionForUser(ctx, id, instance, uid)
			if snapshot != nil {
				snapshot.ReceivingAccount = nil
			}
			return officeResultOf(snapshot, err)
		case "SEAL":
			return officeResultOf(svc.NewSealApplicationService().Submission(ctx, id, instance, uid))
		case "PAYMENT", "PAYMENT_RETRY":
			return officeResultOf(svc.GetPaymentSubmission(ctx, id, instance, uid))
		}
		return resultError("不支持的办公流程")
	})
	s.AddTool(mcp.NewTool("oa_workflow_preview", mcp.WithDescription("查看当前用户提交时经过的岗位和审批人"), form), func(ctx context.Context, r officeCall) (officeResult, error) {
		return officeResultOf(appr.NewApprovalService().OfficePreview(ctx, r.GetString("form_type", ""), userIDFromContext(ctx)))
	})
	s.AddTool(mcp.NewTool("oa_workflow_submit", mcp.WithDescription("提交本人的草稿。退回重付使用 PAYMENT_RETRY"), form, id, mcp.WithString("comment")), func(ctx context.Context, r officeCall) (officeResult, error) {
		id, err := officeID(r, "id")
		if err != nil {
			return resultError(err.Error())
		}
		t := r.GetString("form_type", "")
		switch t {
		case "EXPENSE", "PAYMENT", "PAYMENT_RETRY", "SEAL":
		default:
			return resultError("不支持的办公流程")
		}
		return officeResultOf(appr.NewApprovalService().Push(ctx, &appr.PushRequest{FormType: t, ResourceID: id, Comment: r.GetString("comment", "")}, userIDFromContext(ctx)))
	})
	s.AddTool(mcp.NewTool("oa_payment_save", mcp.WithDescription("保存采购或服务请款草稿。传 id 时完整替换本人草稿的表单字段。"), mcp.WithNumber("id"), mcp.WithString("category", mcp.Description("请款类别，使用 OA_PAYMENT_CATEGORY 字典编码，如商品采购 GOODS、技术服务 TECH_SERVICE、软件订阅 SOFTWARE、市场推广 MARKETING、办公费用 OFFICE、商务费用 BUSINESS、合同付款 CONTRACT、其他费用 OTHER")), mcp.WithBoolean("ordinary_non_related", mcp.Description("经办人已确认普通非关联交易")), mcp.WithString("beneficiary"), mcp.WithString("bank"), mcp.WithString("account_no"), mcp.WithString("amount", mcp.Description("人民币金额字符串")), mcp.WithString("purpose"), mcp.WithString("basis")), func(ctx context.Context, r officeCall) (officeResult, error) {
		p := svc.PaymentInput{Category: r.GetString("category", ""), OrdinaryNonRelated: r.GetBool("ordinary_non_related", false), Beneficiary: r.GetString("beneficiary", ""), Bank: r.GetString("bank", ""), AccountNo: r.GetString("account_no", ""), Amount: r.GetString("amount", ""), Purpose: r.GetString("purpose", ""), Basis: r.GetString("basis", "")}
		s := svc.NewPaymentService()
		uid := userIDFromContext(ctx)
		if _, ok := r.GetArguments()["id"]; ok {
			id, err := officeID(r, "id")
			if err != nil {
				return resultError(err.Error())
			}
			return officeResultOf(id, s.Update(ctx, id, uid, p))
		}
		return officeResultOf(s.Create(ctx, uid, p))
	})
	s.AddTool(mcp.NewTool("oa_payment_get", mcp.WithDescription("查看有权限的请款单、状态和送审记录"), id), func(ctx context.Context, r officeCall) (officeResult, error) {
		id, err := officeID(r, "id")
		if err != nil {
			return resultError(err.Error())
		}
		return officeResultOf(svc.NewPaymentService().Get(ctx, id, userIDFromContext(ctx)))
	})
	s.AddTool(mcp.NewTool("oa_seal_list", mcp.WithDescription("查询可选公章"), mcp.WithNumber("page")), func(ctx context.Context, r officeCall) (officeResult, error) {
		p, z := mcpPage(r)
		rows, _, err := svc.NewSealService().List(ctx, p, z, "", "OFFICIAL", "1")
		return officeResultOf(rows, err)
	})
	s.AddTool(mcp.NewTool("oa_seal_save", mcp.WithDescription("为普通非合同文件或合同文件申请使用公章，或传 id 完整更新本人草稿。"), mcp.WithNumber("id"), mcp.WithString("scope", mcp.Required(), mcp.Enum(oa.GeneralSealScope, oa.ContractSealScope)), mcp.WithNumber("seal_id", mcp.Required()), mcp.WithString("title", mcp.Required()), mcp.WithString("reason", mcp.Required()), mcp.WithString("seal_date", mcp.Required(), mcp.Description("YYYY-MM-DD")), mcp.WithNumber("copies", mcp.Required())), func(ctx context.Context, r officeCall) (officeResult, error) {
		sid, err := officeID(r, "seal_id")
		if err != nil {
			return resultError(err.Error())
		}
		n, err := officeID(r, "copies")
		if err != nil {
			return resultError(err.Error())
		}
		p := svc.CreateSealApplicationRequest{Scope: r.GetString("scope", ""), SealID: sid, Title: r.GetString("title", ""), Reason: r.GetString("reason", ""), SealDate: r.GetString("seal_date", ""), Copies: int(n)}
		s := svc.NewSealApplicationService()
		uid := userIDFromContext(ctx)
		if _, ok := r.GetArguments()["id"]; ok {
			id, err := officeID(r, "id")
			if err != nil {
				return resultError(err.Error())
			}
			return officeResultOf(id, s.Update(ctx, id, &svc.UpdateSealApplicationRequest{Scope: p.Scope, SealID: sid, Title: p.Title, Reason: p.Reason, SealDate: p.SealDate, Copies: p.Copies}, uid))
		}
		return officeResultOf(s.Create(ctx, &p, uid))
	})
	s.AddTool(mcp.NewTool("oa_seal_get", mcp.WithDescription("查看有权限的用章申请及办结状态"), id), func(ctx context.Context, r officeCall) (officeResult, error) {
		id, err := officeID(r, "id")
		if err != nil {
			return resultError(err.Error())
		}
		return officeResultOf(svc.NewSealApplicationService().GetByID(ctx, id, userIDFromContext(ctx)))
	})
	s.AddTool(mcp.NewTool("oa_document_upload", mcp.WithDescription("上传本人单据的私有材料。报销填写 kind，用章上传定稿 PDF。"), id, mcp.WithString("form_type", mcp.Required(), mcp.Enum("EXPENSE", "PAYMENT", "SEAL")), mcp.WithString("kind", mcp.Enum("INVOICE", "PURCHASE_APPROVAL", "SALES_LIST", "VOUCHER")), mcp.WithString("filename", mcp.Required()), mcp.WithString("data_base64", mcp.Required())), func(ctx context.Context, r officeCall) (officeResult, error) {
		id, err := officeID(r, "id")
		if err != nil {
			return resultError(err.Error())
		}
		enc := r.GetString("data_base64", "")
		if len(enc) > base64.StdEncoding.EncodedLen(api.EvidenceMaxBytes) {
			return resultError("材料超过大小限制")
		}
		data, err := base64.StdEncoding.DecodeString(enc)
		if err != nil {
			return resultError("材料 Base64 格式错误")
		}
		t := r.GetString("form_type", "")
		name := r.GetString("filename", "")
		uid := userIDFromContext(ctx)
		switch t {
		case "SEAL":
			return officeResultOf(svc.NewSealApplicationService().UploadDocument(ctx, id, uid, name, data))
		case "PAYMENT", "EXPENSE":
			return officeResultOf(api.SaveEvidenceBytes(ctx, t, id, uid, r.GetString("kind", ""), name, data))
		}
		return officeResultOf(nil, errors.New("不支持的材料类型"))
	})
}
