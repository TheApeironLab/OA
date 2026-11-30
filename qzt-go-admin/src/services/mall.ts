import request from '../utils/request'
import type { PageParams } from '../types'
import type {
  MallCoupon,
  MallCouponPayload,
  MallOrder,
  MallOrderDetail,
  MallOrderStatus,
  MallOrderTrack,
  MallPromotion,
  MallPromotionPayload,
} from '../types/mall'

interface PageResult<T> { list: T[]; total: number }

export interface MallOrderQuery extends PageParams {
  status?: MallOrderStatus
  keyword?: string
}

export const listMallOrders = (params?: MallOrderQuery) =>
  request.get<unknown, PageResult<MallOrder>>('/mall/orders', { params })

export const getMallOrder = (id: number) =>
  request.get<unknown, MallOrderDetail>(`/mall/orders/${id}`)

/** 状态流转(P-M1 已收窄:仅接受 status=5 取消;常规操作走下方专用接口) */
export const updateMallOrderStatus = (id: number, status: MallOrderStatus) =>
  request.put(`/mall/orders/${id}/status`, { status })

/** 确认收款(线下收款登记;仅待支付单,成功后订单变已支付并自动生成 PSI 销售单) */
export const markPaidMallOrder = (id: number) =>
  request.put(`/mall/orders/${id}/mark-paid`)

/** 发货(仅已支付单) */
export const shipMallOrder = (id: number, data: { shipping_company: string; tracking_no: string }) =>
  request.put(`/mall/orders/${id}/ship`, data)

/** 管理员取消(仅待支付单;自动回退优惠券) */
export const cancelMallOrder = (id: number, reason?: string) =>
  request.put(`/mall/orders/${id}/cancel`, { reason })

/** 订单轨迹列表(追加写:下单/支付/发货/收货/取消/关闭各写一条) */
export const listMallOrderTracks = (id: number) =>
  request.get<unknown, MallOrderTrack[]>(`/mall/orders/${id}/tracks`)

/** 手动生成 PSI 销售单(下单时无默认仓库的订单) */
export const generateMallSalesOrder = (id: number, warehouseId: number) =>
  request.post<unknown, { sales_order_no: string }>(`/mall/orders/${id}/generate-sales-order`, { warehouse_id: warehouseId })

// ---------- 优惠券(admin,/mall/admin/coupons) ----------

export interface MallCouponQuery extends PageParams {
  keyword?: string
}

export const listMallCoupons = (params?: MallCouponQuery) =>
  request.get<unknown, PageResult<MallCoupon>>('/mall/admin/coupons', { params })

export const createMallCoupon = (data: MallCouponPayload) =>
  request.post('/mall/admin/coupons', data)

/** 半增量更新(含 status 启停) */
export const updateMallCoupon = (id: number, data: Partial<MallCouponPayload>) =>
  request.put(`/mall/admin/coupons/${id}`, data)

/** 软删除 */
export const deleteMallCoupon = (id: number) =>
  request.delete(`/mall/admin/coupons/${id}`)

// ---------- 限时特价(admin,/mall/admin/promotions) ----------

export const listMallPromotions = (params?: PageParams) =>
  request.get<unknown, PageResult<MallPromotion>>('/mall/admin/promotions', { params })

export const createMallPromotion = (data: MallPromotionPayload) =>
  request.post('/mall/admin/promotions', data)

/** 半增量更新(含 status 启停) */
export const updateMallPromotion = (id: number, data: Partial<MallPromotionPayload>) =>
  request.put(`/mall/admin/promotions/${id}`, data)

export const deleteMallPromotion = (id: number) =>
  request.delete(`/mall/admin/promotions/${id}`)
