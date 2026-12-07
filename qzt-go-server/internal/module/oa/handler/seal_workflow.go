package handler

import (
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"qzt-go-server/internal/middleware"
	"qzt-go-server/internal/module/oa/service"
	"qzt-go-server/internal/module/system/errcode"
	response "qzt-go-server/pkg/xresponse"
)

func (h *SealApplicationHandler) UploadDocument(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, errcode.ErrParam, "申请编号无效")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxSealDocumentBytes+(1<<20))
	f, err := c.FormFile("file")
	if err != nil || f.Size > service.MaxSealDocumentBytes {
		response.Fail(c, errcode.ErrParam, "请选择不超过 8 MiB 的定稿")
		return
	}
	reader, err := f.Open()
	if err != nil {
		response.Fail(c, errcode.ErrParam, "读取定稿失败")
		return
	}
	defer reader.Close()
	content, err := io.ReadAll(io.LimitReader(reader, service.MaxSealDocumentBytes+1))
	if err != nil {
		response.Fail(c, errcode.ErrParam, "读取定稿失败")
		return
	}
	doc, err := h.svc.UploadDocument(c.Request.Context(), uint(id), middleware.GetUserID(c), f.Filename, content)
	if err != nil {
		response.Fail(c, errcode.ErrParam, err.Error())
		return
	}
	response.OK(c, doc)
}
func (h *SealApplicationHandler) DownloadDocument(c *gin.Context) {
	id, e1 := strconv.ParseUint(c.Param("id"), 10, 64)
	v, e2 := strconv.ParseUint(c.Param("version"), 10, 64)
	if e1 != nil || e2 != nil || id == 0 || v == 0 {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	doc, err := h.svc.DownloadDocument(c.Request.Context(), uint(id), uint(v), middleware.GetUserID(c))
	if err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": doc.FileName}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, "application/octet-stream", doc.Content)
}
func (h *SealApplicationHandler) Complete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, errcode.ErrParam, "申请编号无效")
		return
	}
	var req service.CompleteSealRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "请填写定稿版本、校验值和实际份数")
		return
	}
	if err := h.svc.Complete(c.Request.Context(), uint(id), middleware.GetUserID(c), &req); err != nil {
		response.Fail(c, errcode.ErrParam, err.Error())
		return
	}
	response.OK(c, nil)
}

func (h *SealApplicationHandler) Submission(c *gin.Context) {
	id, e1 := strconv.ParseUint(c.Param("id"), 10, 64)
	instanceID, e2 := strconv.ParseUint(c.Param("instance"), 10, 64)
	if e1 != nil || e2 != nil {
		response.Fail(c, errcode.ErrParam, "申请或审批实例编号无效")
		return
	}
	result, err := h.svc.Submission(c.Request.Context(), uint(id), uint(instanceID), middleware.GetUserID(c))
	if err != nil {
		response.Fail(c, errcode.ErrNotFound, err.Error())
		return
	}
	response.OK(c, result)
}
