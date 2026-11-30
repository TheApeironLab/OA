import { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Button, Form, Input, Popup, Stepper, TextArea } from 'antd-mobile'
import { RightOutline } from 'antd-mobile-icons'
import {
  clearServerCart,
  createOrder,
  listAddresses,
  listMyCoupons,
  listServerCart,
  removeServerCartItem,
  updateServerCartItem,
} from '../../services/mall'
import { useCartStore } from '../../stores/cart'
import { useUserStore } from '../../stores/user'
import type { MallAddress, UserCouponItem } from '../../types/mall'

/** 结算清单行:匿名来自 localStorage 购物车,登录来自服务端购物车(仅有效项;cartId 为服务端条目 ID) */
interface CheckoutLine {
  productId: number
  skuId: number
  name: string
  spec: string
  price: string
  quantity: number
  /** 服务端购物车条目 ID(匿名模式为 0) */
  cartId: number
}

/** 确认下单:收货信息(登录优先地址簿) + 选券 → 提交 → 登录跳订单详情/匿名展示订单号 */
export default function Checkout() {
  const navigate = useNavigate()
  const { items, clear } = useCartStore()
  const token = useUserStore((s) => s.token)
  const [submitting, setSubmitting] = useState(false)
  const [done, setDone] = useState<{ orderNo: string; amount: string; discount: number } | null>(null)
  const [form] = Form.useForm()
  const [myCoupons, setMyCoupons] = useState<UserCouponItem[]>([])
  const [selectedCoupon, setSelectedCoupon] = useState<UserCouponItem | null>(null)
  const [couponPopup, setCouponPopup] = useState(false)

  // 服务端购物车(登录):本地 state 承载清单,改量/删除直接同步服务端
  const [serverLines, setServerLines] = useState<CheckoutLine[]>([])
  const [cartLoading, setCartLoading] = useState(false)

  // 地址簿(登录):默认地址回填表单,可切换/手填;提交时地址簿项带 address_id
  const [addresses, setAddresses] = useState<MallAddress[]>([])
  const [selectedAddressId, setSelectedAddressId] = useState<number | null>(null)
  const [addressPopup, setAddressPopup] = useState(false)

  const guestLines: CheckoutLine[] = items.map((it) => ({
    productId: it.productId,
    skuId: it.skuId,
    name: it.name,
    spec: it.spec,
    price: it.price,
    quantity: it.quantity,
    cartId: 0,
  }))
  const lines = token ? serverLines : guestLines
  const total = lines.reduce((s, it) => s + Number(it.price) * it.quantity, 0)

  useEffect(() => {
    if (!token) return
    setCartLoading(true)
    listServerCart()
      .then((list) =>
        setServerLines(
          list
            .filter((it) => it.active)
            .map((it) => ({
              productId: it.product_id,
              skuId: it.sku_id,
              name: it.product_name,
              spec: it.spec,
              price: it.price,
              quantity: Number(it.quantity),
              cartId: it.id,
            })),
        ),
      )
      .catch(() => undefined) // 拦截器已 Toast
      .finally(() => setCartLoading(false))
    listAddresses()
      .then((list) => {
        setAddresses(list)
        // 默认优先:is_default=1,否则第一条;回填表单并记住 address_id
        const picked = list.find((a) => a.is_default === 1) ?? list[0]
        if (picked) {
          form.setFieldsValue({
            contact_name: picked.contact_name,
            contact_phone: picked.contact_phone,
            address: `${picked.region} ${picked.detail}`.trim(),
          })
          setSelectedAddressId(picked.id)
        }
      })
      .catch(() => undefined)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token])

  // 已登录时拉取本人券包,结算页筛出可用券
  useEffect(() => {
    if (!token) return
    listMyCoupons()
      .then(setMyCoupons)
      .catch(() => undefined)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token])

  /** 服务端清单改量:本地即时生效 + PUT 服务端(失败回拉服务端真相) */
  const changeServerQty = (line: CheckoutLine, qty: number) => {
    setServerLines((prev) => prev.map((it) => (it.skuId === line.skuId ? { ...it, quantity: qty } : it)))
    updateServerCartItem(line.cartId, qty).catch(() => {
      setCartLoading(true)
      listServerCart()
        .then((list) =>
          setServerLines(
            list
              .filter((s) => s.active)
              .map((s) => ({
                productId: s.product_id,
                skuId: s.sku_id,
                name: s.product_name,
                spec: s.spec,
                price: s.price,
                quantity: Number(s.quantity),
                cartId: s.id,
              })),
          ),
        )
        .catch(() => undefined)
        .finally(() => setCartLoading(false))
    })
  }

  /** 服务端清单删除:本地即时生效 + DELETE 服务端 */
  const removeServerLine = (line: CheckoutLine) => {
    setServerLines((prev) => prev.filter((it) => it.skuId !== line.skuId))
    removeServerCartItem(line.cartId).catch(() => undefined)
  }

  /** 可用券:未使用且满减门槛 <= 当前合计 */
  const usableCoupons = useMemo(
    () => myCoupons.filter((c) => c.status === 1 && Number(c.threshold) <= total),
    [myCoupons, total],
  )
  const discount = selectedCoupon ? Number(selectedCoupon.discount) : 0
  const payable = Math.max(total - discount, 0)

  /** 手动改动收货三字段即视为放弃地址簿项,提交回落手填模式 */
  const manualEdit = () => setSelectedAddressId(null)

  /** 地址簿点选:回填表单 + 记住 address_id */
  const pickAddress = (a: MallAddress) => {
    form.setFieldsValue({
      contact_name: a.contact_name,
      contact_phone: a.contact_phone,
      address: `${a.region} ${a.detail}`.trim(),
    })
    setSelectedAddressId(a.id)
    setAddressPopup(false)
  }

  /** 切回手填模式 */
  const useManualAddress = () => {
    setSelectedAddressId(null)
    setAddressPopup(false)
  }

  const selectedAddress = addresses.find((a) => a.id === selectedAddressId) ?? null

  const submitOrder = async (values: { contact_name?: string; contact_phone?: string; address?: string; remark?: string }) => {
    setSubmitting(true)
    try {
      const res = await createOrder({
        items: lines.map((it) => ({ product_id: it.productId, sku_id: it.skuId, quantity: it.quantity })),
        contact_name: String(values.contact_name || ''),
        contact_phone: String(values.contact_phone || ''),
        address: String(values.address || ''),
        remark: values.remark ? String(values.remark) : undefined,
        coupon_no: token && selectedCoupon ? selectedCoupon.coupon_no : undefined,
        address_id: token && selectedAddressId ? selectedAddressId : undefined,
      })
      if (token) {
        // 服务端购物车不随下单自动清空(后端设计),前端下单成功后清掉
        clearServerCart().catch(() => undefined)
        navigate(`/order/detail?no=${encodeURIComponent(res.order_no)}`, { replace: true })
        return
      }
      clear()
      setDone({
        orderNo: res.order_no,
        amount: Number(res.total_amount).toFixed(2),
        discount: Number(res.discount_amount ?? 0),
      })
    } catch {
      // 拦截器已 Toast(券失效/门槛不足等)
    } finally {
      setSubmitting(false)
    }
  }

  if (done) {
    return (
      <div className="page">
        <div className="topbar">
          <div className="topbar-title">下单结果</div>
        </div>
        <div className="card" style={{ margin: 20, padding: '34px 24px', textAlign: 'center' }}>
          <div className="success-ring">
            <svg width="34" height="34" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M20 6 9 17l-5-5" />
            </svg>
          </div>
          <div style={{ fontSize: 18, fontWeight: 700, marginTop: 14, color: 'var(--ink)' }}>下单成功</div>
          {done.discount > 0 && (
            <div style={{ color: 'var(--accent)', fontSize: 13, marginTop: 8, fontWeight: 600 }}>
              优惠券已抵扣 ¥{done.discount.toFixed(2)}
            </div>
          )}
          <div style={{ color: 'var(--ink-3)', fontSize: 13, marginTop: 6 }}>
            应付 ¥{done.amount},商家确认后将联系您安排发货
          </div>
          <div className="order-no-box">{done.orderNo}</div>
          <div style={{ color: 'var(--ink-3)', fontSize: 12, marginTop: 8 }}>请保存订单号,可用于查询进度</div>
          <div style={{ display: 'flex', gap: 10, marginTop: 24 }}>
            <Button fill="outline" color="primary" style={{ flex: 1, borderRadius: 999 }} onClick={() => navigate(`/order/query?no=${done.orderNo}`)}>
              查看订单
            </Button>
            <Button
              color="primary"
              style={{
                flex: 1,
                borderRadius: 999,
                background: 'linear-gradient(135deg, var(--brand-500), var(--brand-700))',
                border: 'none',
              }}
              onClick={() => navigate('/goods')}
            >
              继续逛逛
            </Button>
          </div>
        </div>
      </div>
    )
  }

  if (lines.length === 0) {
    return (
      <div className="page">
        <div className="topbar">
          <a className="topbar-back" onClick={() => navigate(-1)}>
            ‹
          </a>
          <div className="topbar-title">确认下单</div>
          <div style={{ width: 26 }} />
        </div>
        {cartLoading ? (
          <div style={{ padding: 16 }}>
            <div className="card" style={{ height: 90 }} />
          </div>
        ) : (
          <div className="empty-tip">没有待结算商品</div>
        )}
      </div>
    )
  }

  return (
    <div className="page">
      <div className="topbar">
        <a className="topbar-back" onClick={() => navigate(-1)}>
          ‹
        </a>
        <div className="topbar-title">确认下单</div>
        <div style={{ width: 26 }} />
      </div>

      <div style={{ padding: '10px 12px 0' }}>
        <div className="card">
          <div className="card-title">商品清单</div>
          {lines.map((it) => (
            <div key={it.skuId} style={{ display: 'flex', alignItems: 'center', padding: '6px 0', fontSize: 14 }}>
              <span style={{ flex: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', color: 'var(--ink)' }}>
                {it.name}
                {it.spec && <span style={{ color: 'var(--ink-3)', fontSize: 12 }}>({it.spec})</span>}
              </span>
              {token ? (
                <>
                  <Stepper
                    min={1}
                    max={999}
                    value={it.quantity}
                    style={{ '--button-min-width': '26px', '--height': '26px', '--font-size': '13px' } as never}
                    onChange={(v) => changeServerQty(it, v)}
                  />
                  <a
                    style={{ fontSize: 12, color: 'var(--ink-3)', marginLeft: 10 }}
                    onClick={() => removeServerLine(it)}
                  >
                    删除
                  </a>
                </>
              ) : (
                <span style={{ color: 'var(--ink-3)', margin: '0 8px' }}>×{it.quantity}</span>
              )}
              <span style={{ fontWeight: 600, color: 'var(--ink)', minWidth: 72, textAlign: 'right' }}>
                ¥{(Number(it.price) * it.quantity).toFixed(2)}
              </span>
            </div>
          ))}
          <div style={{ textAlign: 'right', marginTop: 10, paddingTop: 10, borderTop: '1px dashed var(--line)', fontSize: 14 }}>
            合计 <span className="price" style={{ fontSize: 22 }}>¥{total.toFixed(2)}</span>
            {selectedCoupon && (
              <>
                <div style={{ marginTop: 4, fontSize: 13, color: 'var(--accent)' }}>
                  优惠券抵扣 <span style={{ fontWeight: 700 }}>-¥{discount.toFixed(2)}</span>
                </div>
                <div style={{ marginTop: 2 }}>
                  应付 <span className="price" style={{ fontSize: 20 }}>¥{payable.toFixed(2)}</span>
                </div>
              </>
            )}
          </div>
        </div>

        {/* 优惠券入口:已登录可选券;匿名给一行小字提示 */}
        {token ? (
          <>
            <div
              className="card"
              style={{ display: 'flex', alignItems: 'center', padding: '14px 14px', cursor: 'pointer' }}
              onClick={() => setCouponPopup(true)}
            >
              <span style={{ fontSize: 15, fontWeight: 700, color: 'var(--ink)' }}>优惠券</span>
              <div style={{ flex: 1 }} />
              <span style={{ fontSize: 13, marginRight: 6, color: selectedCoupon ? 'var(--accent)' : 'var(--ink-3)' }}>
                {usableCoupons.length === 0
                  ? '暂无可用券'
                  : selectedCoupon
                    ? `-¥${discount.toFixed(2)}(满¥${Number(selectedCoupon.threshold).toFixed(0)})`
                    : `${usableCoupons.length} 张可用`}
              </span>
              <RightOutline fontSize={12} color="#93a0b8" />
            </div>

            <Popup
              visible={couponPopup}
              onMaskClick={() => setCouponPopup(false)}
              bodyStyle={{ borderTopLeftRadius: 12, borderTopRightRadius: 12, maxHeight: '70vh', overflowY: 'auto' }}
            >
              <div style={{ padding: 16 }}>
                <div style={{ fontSize: 15, fontWeight: 700, color: 'var(--ink)', marginBottom: 12 }}>选择优惠券</div>
                <div
                  className="coupon-card"
                  style={{ cursor: 'pointer' }}
                  onClick={() => {
                    setSelectedCoupon(null)
                    setCouponPopup(false)
                  }}
                >
                  <div style={{ flex: 1, fontSize: 14, color: 'var(--ink)' }}>不使用优惠券</div>
                  {!selectedCoupon && <span style={{ color: 'var(--brand-500)', fontSize: 18, fontWeight: 700 }}>✓</span>}
                </div>
                {usableCoupons.map((c) => (
                  <div
                    key={c.id}
                    className="coupon-card"
                    style={{ marginTop: 10, cursor: 'pointer' }}
                    onClick={() => {
                      setSelectedCoupon(c)
                      setCouponPopup(false)
                    }}
                  >
                    <div className="coupon-face">
                      <span style={{ fontSize: 12 }}>¥</span>
                      <span style={{ fontSize: 22, fontWeight: 800 }}>{Number(c.discount).toFixed(0)}</span>
                    </div>
                    <div className="coupon-divider" />
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <div style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink)' }}>{c.name}</div>
                      <div style={{ fontSize: 11, color: 'var(--ink-3)', marginTop: 2 }}>
                        满 ¥{Number(c.threshold).toFixed(0)} 可用 · 有效期至 {c.end_at}
                      </div>
                    </div>
                    {selectedCoupon?.id === c.id && (
                      <span style={{ color: 'var(--brand-500)', fontSize: 18, fontWeight: 700 }}>✓</span>
                    )}
                  </div>
                ))}
                {usableCoupons.length === 0 && (
                  <div style={{ textAlign: 'center', color: 'var(--ink-3)', fontSize: 13, padding: '16px 0 8px' }}>
                    当前合计不满券门槛,或暂无未使用券
                  </div>
                )}
                <div style={{ marginTop: 12, textAlign: 'center' }}>
                  <Button
                    block
                    fill="none"
                    size="small"
                    onClick={() => {
                      setCouponPopup(false)
                      navigate('/coupons')
                    }}
                    style={{ '--text-color': 'var(--brand-500)' } as never}
                  >
                    去领券中心看更多 ›
                  </Button>
                </div>
              </div>
            </Popup>
          </>
        ) : (
          <div style={{ textAlign: 'center', fontSize: 12, color: 'var(--ink-3)', padding: '2px 0' }}>
            <a style={{ color: 'var(--brand-500)' }} onClick={() => navigate('/login', { state: { from: '/checkout' } })}>
              登录
            </a>
            后可使用优惠券
          </div>
        )}

        <div className="card">
          <div className="card-title" style={{ display: 'flex', alignItems: 'center' }}>
            收货信息
            <div style={{ flex: 1 }} />
            {token && (
              <a style={{ fontSize: 12, fontWeight: 400, color: 'var(--brand-500)' }} onClick={() => setAddressPopup(true)}>
                切换地址
              </a>
            )}
          </div>

          {token && (
            <div
              style={{
                background: selectedAddress ? 'rgba(15,76,129,.06)' : '#f7f8fa',
                border: '1px dashed ' + (selectedAddress ? 'rgba(15,76,129,.3)' : 'var(--line)'),
                borderRadius: 10,
                padding: '8px 12px',
                marginBottom: 12,
                fontSize: 13,
                color: 'var(--ink-2)',
              }}
            >
              {selectedAddress ? (
                <>
                  <span style={{ fontWeight: 600, color: 'var(--brand-700)' }}>
                    {selectedAddress.contact_name} {selectedAddress.contact_phone}
                  </span>
                  <div style={{ marginTop: 2 }}>
                    {selectedAddress.region} {selectedAddress.detail}
                    {selectedAddress.is_default === 1 && (
                      <span style={{ fontSize: 11, color: 'var(--brand-500)', marginLeft: 6 }}>(默认)</span>
                    )}
                  </div>
                </>
              ) : (
                <span>{addresses.length === 0 ? '暂无地址簿地址,请手动填写;' : '手动填写收货信息;'}也可点右上角「切换地址」选择</span>
              )}
            </div>
          )}

          <Form
            layout="vertical"
            form={form}
            onFinish={submitOrder}
            footer={
              <Button
                block
                color="primary"
                size="large"
                loading={submitting}
                style={{
                  borderRadius: 999,
                  background: 'linear-gradient(135deg, var(--brand-500), var(--brand-700))',
                  border: 'none',
                  boxShadow: '0 4px 14px rgba(15,76,129,.35)',
                }}
                onClick={() => form.submit()}
              >
                提交订单(货到付款/商家联系)
              </Button>
            }
          >
            <Form.Item name="contact_name" label="收货人" rules={[{ required: true, message: '请填写收货人姓名' }]}>
              <Input placeholder="收货人姓名" maxLength={30} onChange={manualEdit} />
            </Form.Item>
            <Form.Item
              name="contact_phone"
              label="联系电话"
              rules={[
                { required: true, message: '请填写手机号' },
                { pattern: /^1[3-9]\d{9}$/, message: '手机号格式不正确' },
              ]}
            >
              <Input type="tel" placeholder="11 位手机号" maxLength={11} onChange={manualEdit} />
            </Form.Item>
            <Form.Item name="address" label="收货地址" rules={[{ required: true, message: '请填写收货地址' }]}>
              <TextArea placeholder="省市区 + 详细地址" maxLength={200} rows={2} onChange={manualEdit} />
            </Form.Item>
            <Form.Item name="remark" label="备注(选填)">
              <TextArea placeholder="留言备注" maxLength={200} rows={2} />
            </Form.Item>
          </Form>
        </div>
      </div>

      {/* 地址簿选择弹层:点选回填表单;底部管理/新地址入口 */}
      <Popup
        visible={addressPopup}
        onMaskClick={() => setAddressPopup(false)}
        bodyStyle={{ borderTopLeftRadius: 12, borderTopRightRadius: 12, maxHeight: '70vh', overflowY: 'auto' }}
      >
        <div style={{ padding: 16 }}>
          <div style={{ fontSize: 15, fontWeight: 700, color: 'var(--ink)', marginBottom: 12 }}>选择收货地址</div>
          {addresses.length === 0 ? (
            <div className="empty-tip" style={{ padding: '24px 0' }}>
              还没有收货地址,先去新增一个吧
            </div>
          ) : (
            addresses.map((a) => (
              <div
                key={a.id}
                className="card"
                style={{ cursor: 'pointer', marginTop: a.id === addresses[0].id ? 0 : 10 }}
                onClick={() => pickAddress(a)}
              >
                <div style={{ display: 'flex', alignItems: 'center' }}>
                  <span style={{ fontSize: 14, fontWeight: 600, color: 'var(--ink)' }}>
                    {a.contact_name} {a.contact_phone}
                  </span>
                  {a.is_default === 1 && (
                    <span className="stock-tag" style={{ marginLeft: 8 }}>
                      默认
                    </span>
                  )}
                  <div style={{ flex: 1 }} />
                  {selectedAddressId === a.id && (
                    <span style={{ color: 'var(--brand-500)', fontSize: 18, fontWeight: 700 }}>✓</span>
                  )}
                </div>
                <div style={{ fontSize: 12.5, color: 'var(--ink-3)', marginTop: 4 }}>
                  {a.region} {a.detail}
                </div>
              </div>
            ))
          )}
          <div style={{ display: 'flex', justifyContent: 'space-between', marginTop: 14 }}>
            <Button fill="none" size="small" style={{ '--text-color': 'var(--brand-500)' } as never} onClick={() => navigate('/address')}>
              管理收货地址 ›
            </Button>
            <Button fill="none" size="small" style={{ '--text-color': 'var(--brand-500)' } as never} onClick={useManualAddress}>
              使用新地址(手动填写)
            </Button>
          </div>
        </div>
      </Popup>
    </div>
  )
}
