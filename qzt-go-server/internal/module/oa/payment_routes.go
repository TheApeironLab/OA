package oa

import (
	"qzt-go-server/internal/app"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"qzt-go-server/internal/middleware"
	"qzt-go-server/internal/module/oa/service"
	"qzt-go-server/internal/module/system/errcode"
	system "qzt-go-server/internal/module/system/service"
	response "qzt-go-server/pkg/xresponse"
)

func paymentID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		response.Fail(c, errcode.ErrParam, "无效的请款单 ID")
		return 0, false
	}
	return uint(id), true
}

func paymentResult(c *gin.Context, data any, err error) {
	if err != nil {
		response.Fail(c, errcode.ErrParam, err.Error())
		return
	}
	response.OK(c, data)
}

func registerPaymentRoutes(auth *gin.RouterGroup) {
	group := auth.Group("/payment-requests")
	svc := service.NewPaymentService()
	group.GET("", func(c *gin.Context) {
		p := system.GetPagination(c)
		data, err := svc.List(c.Request.Context(), middleware.GetUserID(c), p.Page, p.PageSize, c.Query("queue"))
		paymentResult(c, data, err)
	})
	group.GET("/:id", func(c *gin.Context) {
		id, ok := paymentID(c)
		if !ok {
			return
		}
		data, err := svc.Get(c.Request.Context(), id, middleware.GetUserID(c))
		paymentResult(c, data, err)
	})
	group.GET("/:id/submissions/:instance", func(c *gin.Context) {
		id, ok := paymentID(c)
		if !ok {
			return
		}
		instanceID, err := strconv.ParseUint(c.Param("instance"), 10, 32)
		if err != nil || instanceID == 0 {
			response.Fail(c, errcode.ErrParam, "无效的审批实例")
			return
		}
		data, err := service.GetPaymentSubmission(c.Request.Context(), id, uint(instanceID), middleware.GetUserID(c))
		paymentResult(c, data, err)
	})
	group.GET("/:id/submissions/:instance/evidence/:attachment/sign", func(c *gin.Context) {
		id, ok := paymentID(c)
		if !ok {
			return
		}
		instanceID, e1 := strconv.ParseUint(c.Param("instance"), 10, 64)
		fileID, e2 := strconv.ParseUint(c.Param("attachment"), 10, 64)
		if e1 != nil || e2 != nil || instanceID == 0 || fileID == 0 {
			response.Fail(c, errcode.ErrParam, "审批实例或附件编号无效")
			return
		}
		key, err := service.PaymentSnapshotEvidence(c.Request.Context(), id, uint(instanceID), uint(fileID), middleware.GetUserID(c))
		if err != nil {
			paymentResult(c, nil, err)
			return
		}
		storage := app.GetUploader()
		if storage == nil {
			response.Fail(c, errcode.ErrServer, "私有存储尚未就绪")
			return
		}
		url, err := storage.SignURL(key, 10*time.Minute)
		paymentResult(c, gin.H{"url": url}, err)
	})
	group.POST("", func(c *gin.Context) {
		var input service.PaymentInput
		if err := c.ShouldBindJSON(&input); err != nil {
			response.Fail(c, errcode.ErrParam, "无效的请款资料")
			return
		}
		data, err := svc.Create(c.Request.Context(), middleware.GetUserID(c), input)
		paymentResult(c, data, err)
	})
	group.PUT("/:id", func(c *gin.Context) {
		id, ok := paymentID(c)
		if !ok {
			return
		}
		var input service.PaymentInput
		if err := c.ShouldBindJSON(&input); err != nil {
			response.Fail(c, errcode.ErrParam, "无效的请款资料")
			return
		}
		paymentResult(c, nil, svc.Update(c.Request.Context(), id, middleware.GetUserID(c), input))
	})
	group.POST("/:id/mark-paid", func(c *gin.Context) {
		id, ok := paymentID(c)
		if !ok {
			return
		}
		var input service.PaymentReceipt
		if err := c.ShouldBindJSON(&input); err != nil {
			response.Fail(c, errcode.ErrParam, "无效的付款记录")
			return
		}
		paymentResult(c, nil, svc.MarkPaid(c.Request.Context(), id, middleware.GetUserID(c), input))
	})
	group.POST("/:id/return", func(c *gin.Context) {
		id, ok := paymentID(c)
		if !ok {
			return
		}
		var input service.PaymentReturn
		if err := c.ShouldBindJSON(&input); err != nil {
			response.Fail(c, errcode.ErrParam, "无效的退回资料")
			return
		}
		data, err := svc.Return(c.Request.Context(), id, middleware.GetUserID(c), input)
		if err != nil {
			paymentResult(c, nil, err)
			return
		}
		// The successor can contain an applicant's revised bank information and
		// is not readable by a cashier until approved. Return only its reference.
		paymentResult(c, gin.H{"id": data.ID, "request_no": data.RequestNo, "applicant_id": data.ApplicantID}, nil)
	})
}
