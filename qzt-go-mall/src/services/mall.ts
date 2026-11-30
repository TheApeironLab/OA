import request from '../utils/request'
import type {
  AddressPayload,
  CreateOrderPayload,
  CreateOrderResult,
  MallAddress,
  MallGoods,
  MallUser,
  MyOrderDetail,
  MyOrderPage,
  PayOrderResult,
  PublicCoupon,
  PublicOrder,
  ServerCartItem,
  ServerCartMergeItem,
  UserCouponItem,
} from '../types/mall'

/** 商城商品列表(上架商品,免登录) */
export const listGoods = () => request.get<unknown, MallGoods[]>('/mall/public/goods')

/** 商城下单(匿名可下单;登录买家可带 coupon_no 用券、address_id 用地址簿) */
export const createOrder = (data: CreateOrderPayload) =>
  request.post<unknown, CreateOrderResult>('/mall/public/orders', data)

/** 凭订单号查单 */
export const getOrderByNo = (orderNo: string) =>
  request.get<unknown, PublicOrder>(`/mall/public/orders/${encodeURIComponent(orderNo)}`)

// ── 订单自助操作(公开接口,匿名凭单号可用;登录买家后端自动校验归属)──

/** 模拟支付(仅待支付单可支付) */
export const payOrderMock = (orderNo: string) =>
  request.post<unknown, PayOrderResult>(`/mall/public/orders/${encodeURIComponent(orderNo)}/pay`)

/** 取消订单(仅待支付可取消) */
export const cancelOrder = (orderNo: string, reason?: string) =>
  request.post<unknown, void>(`/mall/public/orders/${encodeURIComponent(orderNo)}/cancel`, reason ? { reason } : {})

/** 确认收货(仅已发货可确认) */
export const confirmOrder = (orderNo: string) =>
  request.post<unknown, void>(`/mall/public/orders/${encodeURIComponent(orderNo)}/confirm`)

// ── 买家账号(/mall/public/auth/* 免鉴权,/mall/auth/* 需 Bearer token)──

/** 注册(仅返回买家用户,登录请调 loginMallUser) */
export const registerMallUser = (data: { phone: string; password: string; nickname?: string }) =>
  request.post<unknown, MallUser>('/mall/public/auth/register', data)

export const loginMallUser = (data: { phone: string; password: string }) =>
  request.post<unknown, { token: string; user: MallUser }>('/mall/public/auth/login', data)

/** 页面 bootstrap 校验:token 有效则返回最新用户资料,失效走拦截器报错 */
export const getMallMe = () => request.get<unknown, MallUser>('/mall/auth/me')

// ── 优惠券 ──

/** 领券中心:可领的公开券列表(免登录可见,领取需登录) */
export const listPublicCoupons = () => request.get<unknown, PublicCoupon[]>('/mall/public/coupons')

/** 领取(需登录;已领过/售罄由后端报错,拦截器 Toast) */
export const claimCoupon = (couponId: number) =>
  request.post<unknown, true>(`/mall/auth/coupons/${couponId}/claim`)

/** 我的券包(需登录) */
export const listMyCoupons = () => request.get<unknown, UserCouponItem[]>('/mall/auth/coupons')

// ── 收货地址簿(需登录)──

/** 地址列表 */
export const listAddresses = () => request.get<unknown, MallAddress[]>('/mall/auth/addresses')

/** 新增地址(后端校验手机号 ^1[3-9]\d{9}$、上限 20 条、首个地址自动默认) */
export const createAddress = (data: AddressPayload) =>
  request.post<unknown, MallAddress>('/mall/auth/addresses', data)

/** 编辑地址 */
export const updateAddress = (id: number, data: AddressPayload) =>
  request.put<unknown, MallAddress>(`/mall/auth/addresses/${id}`, data)

/** 删除地址 */
export const deleteAddress = (id: number) =>
  request.delete<unknown, void>(`/mall/auth/addresses/${id}`)

/** 设为默认地址 */
export const setDefaultAddress = (id: number) =>
  request.put<unknown, void>(`/mall/auth/addresses/${id}/default`)

// ── 服务端购物车(需登录;匿名购物车继续走 stores/cart 的 localStorage,互不影响)──

/** 服务端购物车列表 */
export const listServerCart = () => request.get<unknown, ServerCartItem[]>('/mall/auth/cart')

/** 加购(同 SKU 累加;数量 >0 且 ≤999) */
export const addToServerCart = (data: { product_id: number; sku_id?: number; quantity: number }) =>
  request.post<unknown, void>('/mall/auth/cart', data)

/** 登录时合并本地匿名购物车(无效项被服务端丢弃),返回合并后的服务端购物车 */
export const mergeServerCart = (items: ServerCartMergeItem[]) =>
  request.post<unknown, ServerCartItem[]>('/mall/auth/cart/merge', { items })

/** 改购物车条目数量(id 为购物车条目 ID) */
export const updateServerCartItem = (id: number, quantity: number) =>
  request.put<unknown, void>(`/mall/auth/cart/${id}`, { quantity })

/** 删除单条购物车条目 */
export const removeServerCartItem = (id: number) =>
  request.delete<unknown, void>(`/mall/auth/cart/${id}`)

/** 清空服务端购物车 */
export const clearServerCart = () => request.delete<unknown, void>('/mall/auth/cart')

// ── 我的订单(需登录)──

/** 我的订单分页(status: 1待支付/2已支付/3已发货/4已完成/5已取消/6已关闭,不传查全部) */
export const listMyOrders = (params: { page?: number; page_size?: number; status?: number } = {}) =>
  request.get<unknown, MyOrderPage>('/mall/auth/orders', { params })

/** 我的订单详情(含轨迹与支付记录) */
export const getMyOrderDetail = (orderNo: string) =>
  request.get<unknown, MyOrderDetail>(`/mall/auth/orders/${encodeURIComponent(orderNo)}`)
