package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	buyerauth "qzt-go-server/internal/module/mall/buyerauth"
	"qzt-go-server/internal/module/mall/service"
	syserrcode "qzt-go-server/internal/module/system/errcode"
	response "qzt-go-server/pkg/xresponse"
)

// order_lifecycle.go 商城订单生命周期 handler(P-M1):公开层模拟支付/取消/确认收货、
// 买家层我的订单、管理层收款登记/发货/取消/轨迹。
// 路由分三层,与 coupon.go 一致:public 免登录(挂 MallBuyerOptional,有买家 token
// 则识别身份,无则匿名);auth 需买家 token;admin 需员工 JWT+Casbin。
// 路由挂载在 mall/router.go(本文件只定义 handler 方法)。

// CancelBody 取消订单请求(公开层与管理层共用)。
type CancelBody struct {
	// 取消原因(可空,服务端有默认话术)
	Reason string `json:"reason" binding:"max=255"`
}

// ShipBody 发货请求。
type ShipBody struct {
	// 物流公司
	ShippingCompany string `json:"shipping_company" binding:"required,max=64"`
	// 物流单号
	TrackingNo string `json:"tracking_no" binding:"required,max=64"`
}

// OrderLifecycleHandler 商城订单生命周期 handler。
type OrderLifecycleHandler struct {
	svc *service.OrderLifecycleService
}

// NewOrderLifecycleHandler 构造。
func NewOrderLifecycleHandler() *OrderLifecycleHandler {
	return &OrderLifecycleHandler{svc: service.NewOrderLifecycleService()}
}

// ── 公开层(匿名+Optional 买家 token) ──

// PayMock 模拟支付
// @Summary  商城订单模拟支付(公开)
// @Description  凭订单号模拟支付成功(P-M1 演示通道):匿名单(user_id=0)凭单号可支付,登录买家的订单仅本人可支付;重复调用幂等。P-M2 微信支付将同路径扩展
// @Tags     商城公开
// @Produce  json
// @Param    orderNo  path  string  true  "订单号"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/public/orders/{orderNo}/pay [post]
func (h *OrderLifecycleHandler) PayMock(c *gin.Context) {
	orderNo := c.Param("orderNo")
	result, err := h.svc.PayMock(c.Request.Context(), orderNo, buyerauth.GetBuyerID(c))
	if err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, result)
}

// BuyerCancel 取消订单
// @Summary  商城买家取消待支付订单(公开)
// @Description  仅待支付订单可取消(回退优惠券并记录轨迹);匿名单凭单号可取消,登录买家的订单仅本人可取消;已支付订单请走售后
// @Tags     商城公开
// @Accept   json
// @Produce  json
// @Param    orderNo  path  string      true  "订单号"
// @Param    body     body  CancelBody  true  "取消请求"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/public/orders/{orderNo}/cancel [post]
func (h *OrderLifecycleHandler) BuyerCancel(c *gin.Context) {
	var body CancelBody
	if err := c.ShouldBindJSON(&body); err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误:"+err.Error())
		return
	}
	if err := h.svc.BuyerCancel(c.Request.Context(), c.Param("orderNo"), buyerauth.GetBuyerID(c), body.Reason); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// ConfirmReceive 确认收货
// @Summary  商城买家确认收货(公开)
// @Description  仅已发货订单可确认收货,完成后订单进入已完成并记录轨迹;匿名单凭单号可操作,登录买家的订单仅本人可操作
// @Tags     商城公开
// @Produce  json
// @Param    orderNo  path  string  true  "订单号"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/public/orders/{orderNo}/confirm [post]
func (h *OrderLifecycleHandler) ConfirmReceive(c *gin.Context) {
	if err := h.svc.ConfirmReceive(c.Request.Context(), c.Param("orderNo"), buyerauth.GetBuyerID(c)); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// ── 买家层(mall 买家 token) ──

// MyOrders 我的订单列表
// @Summary  商城买家订单分页
// @Description  当前买家的订单分页(含明细快照),支持状态筛选,新单靠前;需买家 token
// @Tags     商城买家
// @Produce  json
// @Param    page       query  int  false  "页码"
// @Param    page_size  query  int  false  "每页条数"
// @Param    status     query  int  false  "状态(1待支付 2已支付 3已发货 4已完成 5已取消 6已关闭,0全部)"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/orders [get]
func (h *OrderLifecycleHandler) MyOrders(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}
	var status *int8
	if s, err := strconv.Atoi(c.Query("status")); err == nil && s > 0 {
		v := int8(s)
		status = &v
	}
	list, total, err := h.svc.MyOrders(c.Request.Context(), buyerauth.GetBuyerID(c), page, pageSize, status)
	if err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

// MyOrderDetail 我的订单详情
// @Summary  商城买家订单详情
// @Description  按订单号查本人订单(含明细/轨迹/支付单历史);需买家 token
// @Tags     商城买家
// @Produce  json
// @Param    orderNo  path  string  true  "订单号"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/auth/orders/{orderNo} [get]
func (h *OrderLifecycleHandler) MyOrderDetail(c *gin.Context) {
	orderNo := c.Param("orderNo")
	dto, err := h.svc.MyOrderDetail(c.Request.Context(), orderNo, buyerauth.GetBuyerID(c))
	if err != nil {
		response.Fail(c, syserrcode.ErrNotFound, err.Error())
		return
	}
	response.OK(c, dto)
}

// ── 管理层(员工 JWT + 操作日志 + Casbin) ──

// AdminMarkPaid 线下收款登记
// @Summary  订单线下收款登记
// @Description  管理员登记线下收款成功:创建线下通道支付单并统一落账(订单转已支付,幂等);仅待支付订单可操作
// @Tags     商城管理
// @Produce  json
// @Param    id  path  int  true  "订单ID"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/orders/{id}/mark-paid [put]
func (h *OrderLifecycleHandler) AdminMarkPaid(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误")
		return
	}
	if err := h.svc.AdminMarkPaid(c.Request.Context(), uint(id)); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// Ship 发货
// @Summary  订单发货
// @Description  已支付订单发货:落物流公司与单号/发货时间,订单转已发货并记录轨迹
// @Tags     商城管理
// @Accept   json
// @Produce  json
// @Param    id    path  int       true  "订单ID"
// @Param    body  body  ShipBody  true  "发货请求"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/orders/{id}/ship [put]
func (h *OrderLifecycleHandler) Ship(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误")
		return
	}
	var body ShipBody
	if err := c.ShouldBindJSON(&body); err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误:"+err.Error())
		return
	}
	if err := h.svc.ShipOrder(c.Request.Context(), uint(id), body.ShippingCompany, body.TrackingNo); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// AdminCancel 取消订单
// @Summary  订单取消(管理)
// @Description  管理员取消待支付订单(回退优惠券并记录轨迹);已支付订单不可在此取消
// @Tags     商城管理
// @Accept   json
// @Produce  json
// @Param    id    path  int         true  "订单ID"
// @Param    body  body  CancelBody  true  "取消请求"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/orders/{id}/cancel [put]
func (h *OrderLifecycleHandler) AdminCancel(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误")
		return
	}
	var body CancelBody
	if err := c.ShouldBindJSON(&body); err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误:"+err.Error())
		return
	}
	if err := h.svc.AdminCancel(c.Request.Context(), uint(id), body.Reason); err != nil {
		response.Fail(c, syserrcode.ErrServer, err.Error())
		return
	}
	response.OK(c, nil)
}

// ListTracks 订单轨迹
// @Summary  订单轨迹列表
// @Description  按订单 ID 查询订单轨迹(下单/支付/发货/收货/取消/关闭,按发生先后);需员工权限
// @Tags     商城管理
// @Produce  json
// @Param    id  path  int  true  "订单ID"
// @Success  200  {object}  xresponse.Response
// @Router   /mall/orders/{id}/tracks [get]
func (h *OrderLifecycleHandler) ListTracks(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, syserrcode.ErrParam, "参数错误")
		return
	}
	list, err := h.svc.ListTracks(c.Request.Context(), uint(id))
	if err != nil {
		response.Fail(c, syserrcode.ErrNotFound, err.Error())
		return
	}
	response.OK(c, list)
}
