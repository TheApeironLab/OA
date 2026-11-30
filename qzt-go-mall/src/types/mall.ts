/** 与后端 internal/module/mall/service DTO 对齐 */

/** 商城买家账号(注册/登录返回;auth/me 返回同形) */
export interface MallUser {
  id: number
  phone: string
  nickname: string
}

/** 商品规格 SKU(spec 为空 = 默认规格/单规格) */
export interface MallSku {
  id: number
  spec: string
  sku_no: string
  price: string
  image_url: string
  stock_qty: string
  in_stock: boolean
}

export interface MallGoods {
  id: number
  name: string
  product_no: string
  category: string
  unit: string
  standard_price: string
  /** 活动价(null = 无促销);存在时主价显示它,original_price 划线 */
  promo_price: string | null
  original_price: string
  image_url: string
  description: string
  stock_qty: string
  in_stock: boolean
  skus: MallSku[]
}

/** 是否多规格商品(存在规格描述非空的 SKU,或 SKU 多于一条) */
export const isMultiSpec = (g: MallGoods) =>
  (g.skus ?? []).length > 1 || (g.skus ?? []).some((s) => s.spec !== '')

export interface CreateOrderItemPayload {
  product_id: number
  sku_id?: number
  quantity: number
}

export interface CreateOrderPayload {
  items: CreateOrderItemPayload[]
  contact_name: string
  contact_phone: string
  address: string
  remark?: string
  /** 已登录买家使用的优惠券券号;匿名下单不带 */
  coupon_no?: string
  /** 登录买家地址簿 ID;传入时后端以地址簿为准(contact/address 手填字段可省略),匿名不带 */
  address_id?: number
}

export interface CreateOrderResult {
  order_no: string
  total_amount: string
  /** 优惠券抵扣金额(未用券为 0) */
  discount_amount: string
  status: number
  sales_order_no: string
  /** 支付截止时间(null = 不限时) */
  expire_at: string | null
}

export interface PublicOrder {
  order_no: string
  status: number
  status_label: string
  total_amount: string
  discount_amount?: string
  items: { product_name: string; spec: string; quantity: string; unit_price: string; amount: string }[]
  created_at: string
}

// ── 收货地址簿(/mall/auth/addresses,需登录)──

/** 收货地址(is_default: 1 默认 / 0 普通;后端校验手机号、上限 20 条、首个地址自动默认) */
export interface MallAddress {
  id: number
  contact_name: string
  contact_phone: string
  region: string
  detail: string
  is_default: 0 | 1
}

/** 新增/编辑地址请求体(is_default: 1 设为默认) */
export interface AddressPayload {
  contact_name: string
  contact_phone: string
  region: string
  detail: string
  is_default: 0 | 1
}

// ── 服务端购物车(/mall/auth/cart,需登录;匿名购物车继续走 stores/cart 的 localStorage)──

/** 服务端购物车条目(price/quantity 为字符串十进制;active=false = 失效项,不可结算) */
export interface ServerCartItem {
  id: number
  product_id: number
  sku_id: number
  product_name: string
  spec: string
  image_url: string
  price: string
  quantity: string
  stock_qty: string
  in_stock: boolean
  active: boolean
  inactive_reason: string
}

export interface ServerCartAddPayload {
  product_id: number
  sku_id?: number
  quantity: number
}

export interface ServerCartMergeItem {
  product_id: number
  sku_id?: number
  quantity: number
}

// ── 我的订单(/mall/auth/orders,需登录)──

/** 订单明细行(下单时快照;数量/金额为字符串十进制) */
export interface MallOrderItem {
  product_id: number
  sku_id: number
  product_name: string
  spec: string
  quantity: string
  unit_price: string
  amount: string
}

/** 我的订单(MallOrder 全字段 + 状态中文 + 明细;时间字符串,null 表示未发生) */
export interface MyOrder {
  id: number
  order_no: string
  user_id: number
  contact_name: string
  contact_phone: string
  address: string
  remark: string
  total_quantity: string
  total_amount: string
  discount_amount: string
  coupon_no: string
  /** 支付通道 0未支付 1模拟 2微信JSAPI 3余额 */
  pay_channel: number
  pay_at: string | null
  /** 1待支付 2已支付 3已发货 4已完成 5已取消 6已关闭 */
  status: number
  shipping_company: string
  tracking_no: string
  ship_at: string | null
  complete_at: string | null
  close_reason: string
  /** 支付截止(null = 不限时) */
  expire_at: string | null
  psi_order_id: number | null
  created_at: string
  status_label: string
  items: MallOrderItem[]
}

/** 订单轨迹条目 */
export interface MallOrderTrack {
  order_no: string
  content: string
  created_at: string
}

/** 支付单记录(status: 1待支付 2成功 3失败 4已退款) */
export interface MallPayment {
  payment_no: string
  channel: number
  amount: string
  status: number
  trade_no: string
  paid_at: string | null
}

/** 我的订单详情 = 我的订单 + 轨迹 + 支付单历史 */
export interface MyOrderDetail extends MyOrder {
  tracks: MallOrderTrack[]
  payments: MallPayment[]
}

/** 我的订单分页结果 */
export interface MyOrderPage {
  list: MyOrder[]
  total: number
}

/** 模拟支付结果 */
export interface PayOrderResult {
  order_no: string
  status: number
  status_label: string
}

/** 领券中心的可领券(GOODS 公开接口) */
export interface PublicCoupon {
  id: number
  name: string
  /** 满减门槛(满 threshold 可用),字符串金额 */
  threshold: string
  /** 抵扣面额,字符串金额 */
  discount: string
  /** 剩余可领数量 */
  remaining: string
  /** 每人限领张数 */
  per_user_limit: number
}

/** 我的券包条目(status: 1 未使用 / 2 已使用 / 3 已过期) */
export interface UserCouponItem {
  id: number
  coupon_id: number
  coupon_no: string
  /** 后端券包 DTO 为扁平结构(name/threshold/discount 平铺,非嵌套 coupon 对象) */
  name: string
  threshold: string
  discount: string
  status: number
  status_label: string
  used_order_no: string
  used_at: string | null
  start_at: string | null
  end_at: string | null
}
