package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"

	buyerauth "qzt-go-server/internal/module/mall/buyerauth"
	"qzt-go-server/internal/module/mall/service"
	syserrcode "qzt-go-server/internal/module/system/errcode"
	response "qzt-go-server/pkg/xresponse"
)

// buyer.go 商城买家 handler:收货地址簿 + 服务端购物车。
// 本组路由属于「买家层」:买家 token(非员工 Bearer),不进 sys_api、
// 不走员工 JWT/Casbin(见 module/mall/buyerauth 包注释)。

// BuyerHandler 买家地址簿/购物车 handler。
type BuyerHandler struct {
	svc *service.BuyerService
}

// NewBuyerHandler 构造。
func NewBuyerHandler() *BuyerHandler { return &BuyerHandler{svc: service.NewBuyerService()} }

// ── 收货地址簿 ──

// ListAddresses 地址簿列表
// @Summary  商城买家地址簿列表
// @Description  当前买家全部收货地址(默认地址置顶,新地址靠前);需买家 token
// @Tags     商城买家
// @Produce  json
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/addresses [get]
func (h *BuyerHandler) ListAddresses(c *gin.Context) {
	list, err := h.svc.ListAddresses(c.Request.Context(), buyerauth.GetBuyerID(c))
	if err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, list)
}

// CreateAddress 新增收货地址
// @Summary  商城用户新增收货地址
// @Description  收货人/手机号/详细地址必填,每人至多 20 条;is_default=1 或首个地址自动设为默认;需买家 token
// @Tags     商城买家
// @Accept   json
// @Produce  json
// @Param    body  body  service.AddressSaveRequest  true  "地址请求(新增必填 contact_name/contact_phone/detail)"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/addresses [post]
func (h *BuyerHandler) CreateAddress(c *gin.Context) {
	var req service.AddressSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误:"+err.Error())
		return
	}
	addr, err := h.svc.CreateAddress(c.Request.Context(), buyerauth.GetBuyerID(c), &req)
	if err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, addr)
}

// UpdateAddress 更新收货地址
// @Summary  商城买家更新收货地址(半增量)
// @Description  只更新传入字段(nil 不改),设 is_default=1 时自动清旧默认;需买家 token,非本人地址按不存在处理
// @Tags     商城买家
// @Accept   json
// @Produce  json
// @Param    id    path  int                        true  "地址ID"
// @Param    body  body  service.AddressSaveRequest  true  "地址请求(半增量)"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/addresses/{id} [put]
func (h *BuyerHandler) UpdateAddress(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误")
		return
	}
	var req service.AddressSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误:"+err.Error())
		return
	}
	addr, err := h.svc.UpdateAddress(c.Request.Context(), buyerauth.GetBuyerID(c), uint(id), &req)
	if err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, addr)
}

// DeleteAddress 删除收货地址
// @Summary  商城买家删除收货地址
// @Description  软删本人地址;需买家 token,非本人地址按不存在处理
// @Tags     商城买家
// @Produce  json
// @Param    id  path  int  true  "地址ID"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/addresses/{id} [delete]
func (h *BuyerHandler) DeleteAddress(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误")
		return
	}
	if err := h.svc.DeleteAddress(c.Request.Context(), buyerauth.GetBuyerID(c), uint(id)); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// SetDefaultAddress 设默认地址
// @Summary  商城买家设默认收货地址
// @Description  事务内先清旧默认再置新,每买家至多一条默认;需买家 token
// @Tags     商城买家
// @Produce  json
// @Param    id  path  int  true  "地址ID"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/addresses/{id}/default [put]
func (h *BuyerHandler) SetDefaultAddress(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误")
		return
	}
	if err := h.svc.SetDefault(c.Request.Context(), buyerauth.GetBuyerID(c), uint(id)); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// ── 服务端购物车 ──

// UpdateCartBody 修改购物车数量请求体。
type UpdateCartBody struct {
	Quantity decimal.Decimal `json:"quantity" binding:"required"`
}

// GetCart 购物车列表
// @Summary  商城买家购物车列表
// @Description  实时查商品/SKU/库存(价格以结算为准);已下架商品或失效规格的项标记 active=false 并附 inactive_reason;需买家 token
// @Tags     商城买家
// @Produce  json
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/cart [get]
func (h *BuyerHandler) GetCart(c *gin.Context) {
	list, err := h.svc.GetCart(c.Request.Context(), buyerauth.GetBuyerID(c))
	if err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, list)
}

// AddToCart 加入购物车
// @Summary  商城买家加入购物车
// @Description  同 SKU 幂等累加(上限 999),单规格商品 sku_id 传 0 自动取默认规格;需买家 token
// @Tags     商城买家
// @Accept   json
// @Produce  json
// @Param    body  body  service.CartAddRequest  true  "加购请求"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/cart [post]
func (h *BuyerHandler) AddToCart(c *gin.Context) {
	var req service.CartAddRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误:"+err.Error())
		return
	}
	if err := h.svc.AddToCart(c.Request.Context(), buyerauth.GetBuyerID(c), &req); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// UpdateCartItem 修改购物车项数量
// @Summary  商城买家修改购物车数量
// @Description  直接覆盖该项数量(非累加),上限 999;需买家 token,非本人项按不存在处理
// @Tags     商城买家
// @Accept   json
// @Produce  json
// @Param    id    path  int             true  "购物车项ID"
// @Param    body  body  UpdateCartBody  true  "数量"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/cart/{id} [put]
func (h *BuyerHandler) UpdateCartItem(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误")
		return
	}
	var body UpdateCartBody
	if err := c.ShouldBindJSON(&body); err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误:"+err.Error())
		return
	}
	if err := h.svc.UpdateCartItem(c.Request.Context(), buyerauth.GetBuyerID(c), uint(id), body.Quantity); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// RemoveCartItem 移除购物车单项
// @Summary  商城买家移除购物车单项
// @Description  硬删本人购物车项(临时态不留软删);需买家 token
// @Tags     商城买家
// @Produce  json
// @Param    id  path  int  true  "购物车项ID"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/cart/{id} [delete]
func (h *BuyerHandler) RemoveCartItem(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误")
		return
	}
	if err := h.svc.RemoveCartItem(c.Request.Context(), buyerauth.GetBuyerID(c), uint(id)); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// ClearCart 清空购物车
// @Summary  商城买家清空购物车
// @Description  清空当前买家全部购物车项;需买家 token
// @Tags     商城买家
// @Produce  json
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/cart [delete]
func (h *BuyerHandler) ClearCart(c *gin.Context) {
	if err := h.svc.ClearCart(c.Request.Context(), buyerauth.GetBuyerID(c)); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// MergeCart 合并购物车
// @Summary  商城买家合并(匿名)购物车
// @Description  登录后把前端本地购物车迁入服务端:逐项校验加购,失败项(下架/规格失效/超限)跳过不报错,返回合并后全量;需买家 token
// @Tags     商城买家
// @Accept   json
// @Produce  json
// @Param    body  body  service.MergeCartRequest  true  "合并请求(至多 50 项)"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/cart/merge [post]
func (h *BuyerHandler) MergeCart(c *gin.Context) {
	var req service.MergeCartRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误:"+err.Error())
		return
	}
	list, err := h.svc.MergeCart(c.Request.Context(), buyerauth.GetBuyerID(c), req.Items)
	if err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, list)
}
