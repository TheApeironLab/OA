// 与后端 internal/model/mall/ + internal/module/mall/service/ 对齐
// 商城订单(垂直商城:商品复用 crm_product,此处仅订单域)

/** 商城订单状态(P-M1 重定义):1待支付 2已支付 3已发货 4已完成 5已取消 6已关闭(超时) */
export type MallOrderStatus = 1 | 2 | 3 | 4 | 5 | 6

export interface MallOrder {
  id: number
  order_no: string
  /** 买家ID(mall_user;0=匿名下单) */
  user_id: number
  customer_id?: number | null
  contact_name: string
  contact_phone: string
  address: string
  remark?: string
  total_quantity: string
  total_amount: string
  /** 支付通道:0未支付 1模拟 2微信JSAPI 3余额 4线下登记 */
  pay_channel: number
  /** 支付时间 */
  pay_at?: string | null
  status: MallOrderStatus
  /** 物流公司 */
  shipping_company: string
  /** 物流单号 */
  tracking_no: string
  /** 发货时间 */
  ship_at?: string | null
  /** 完成时间 */
  complete_at?: string | null
  /** 取消/关闭原因 */
  close_reason: string
  /** 支付截止(超时关单锚点;null=不限时) */
  expire_at?: string | null
  psi_order_id?: number | null
  created_at: string
  updated_at: string
}

export interface MallOrderItem {
  id: number
  order_id: number
  product_id: number
  sku_id?: number
  product_name: string
  /** 规格描述快照(空 = 默认规格) */
  spec?: string
  quantity: string
  unit_price: string
  amount: string
}

/** 订单详情(管理侧,含客户名与关联销售单号) */
export interface MallOrderDetail extends MallOrder {
  status_label: string
  items: MallOrderItem[]
  customer_name: string
  sales_order_no: string
}

export const MALL_STATUS_TEXT: Record<MallOrderStatus, string> = {
  1: '待支付',
  2: '已支付',
  3: '已发货',
  4: '已完成',
  5: '已取消',
  6: '已关闭',
}

/** 支付通道文案:0未支付 1模拟 2微信JSAPI 3余额 4线下登记 */
export const PAY_CHANNEL_TEXT: Record<number, string> = {
  0: '未支付',
  1: '模拟支付',
  2: '微信支付',
  3: '余额支付',
  4: '线下登记',
}

/** 订单轨迹(追加写:下单/支付/发货/收货/取消/关闭各写一条) */
export interface MallOrderTrack {
  id: number
  order_no: string
  content: string
  created_at: string
}

/** 支付单(统一落账:各通道创建支付单,成功后幂等标记并触发订单支付成功链) */
export interface MallPayment {
  id: number
  /** 支付单号(MP+日期+序号) */
  payment_no: string
  /** 商城订单号 */
  order_no: string
  /** 支付通道:1模拟 2微信JSAPI 3余额 */
  channel: number
  /** 支付金额(=订单应付额) */
  amount: string
  /** 1待支付 2成功 3失败 4已退款 */
  status: 1 | 2 | 3 | 4
  /** 渠道流水号(模拟通道 MOCK 前缀) */
  trade_no: string
  /** 支付成功时间 */
  paid_at?: string | null
  created_at: string
}

// ---------- 商城营销:优惠券 / 限时特价(admin 管理侧) ----------

/** 启停状态:1启用 2停用 */
export type MallEnableStatus = 1 | 2

export const MALL_ENABLE_STATUS_TEXT: Record<MallEnableStatus, string> = { 1: '启用', 2: '停用' }

/** 优惠券(满减券) */
export interface MallCoupon {
  id: number
  name: string
  /** 满减门槛金额(两位小数) */
  threshold: number | string
  /** 优惠金额(两位小数) */
  discount: number | string
  total_count: number
  /** 已领取张数 */
  claimed: number
  /** 每人限领张数 */
  per_user_limit: number
  /** 有效期起止(空 = 长期有效) */
  start_at?: string | null
  end_at?: string | null
  status: MallEnableStatus
  created_at: string
}

export interface MallCouponPayload {
  name: string
  threshold: number
  discount: number
  total_count: number
  per_user_limit: number
  start_at?: string
  end_at?: string
  /** 仅编辑(半增量)时提交 */
  status?: MallEnableStatus
}

/** 限时特价活动 */
export interface MallPromotion {
  id: number
  name: string
  product_id: number
  product_name: string
  /** 促销价(两位小数) */
  promo_price: number | string
  start_at: string
  end_at: string
  status: MallEnableStatus
  created_at: string
}

export interface MallPromotionPayload {
  name: string
  product_id: number
  promo_price: number
  start_at: string
  end_at: string
  /** 仅编辑(半增量)时提交 */
  status?: MallEnableStatus
}
