package handler

import (
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"qzt-go-server/internal/middleware"
	api "qzt-go-server/internal/module/api/service"
	"qzt-go-server/internal/module/system/errcode"
	response "qzt-go-server/pkg/xresponse"
	"strconv"
)

func UploadOfficeEvidence(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, errcode.ErrParam, "单据编号无效")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, api.EvidenceMaxBytes+(1<<20))
	file, err := c.FormFile("file")
	if err != nil {
		response.Fail(c, errcode.ErrParam, "请选择不超过 10 MB 的文件")
		return
	}
	r, err := file.Open()
	if err != nil {
		response.Fail(c, errcode.ErrParam, "文件无法读取")
		return
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, api.EvidenceMaxBytes+1))
	if err != nil {
		response.Fail(c, errcode.ErrParam, "读取附件失败")
		return
	}
	item, err := api.SaveEvidenceBytes(c.Request.Context(), c.Param("type"), uint(id), middleware.GetUserID(c), c.PostForm("kind"), file.Filename, data)
	if err != nil {
		response.Fail(c, errcode.ErrParam, err.Error())
		return
	}
	response.OK(c, item)
}
