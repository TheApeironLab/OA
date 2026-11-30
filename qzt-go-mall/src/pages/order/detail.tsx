import { useCallback, useEffect, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { Button, Skeleton, Tag } from 'antd-mobile'
import { getMyOrderDetail, getOrderByNo } from '../../services/mall'
import { useUserStore } from '../../stores/user'
import type { MyOrderDetail, PublicOrder } from '../../types/mall'
import { OrderActionButtons, orderStatusColor } from './orderActions'

/** 支付通道文案(0未支付 1模拟 2微信JSAPI 3余额) */
const payChannelLabel: Record<number, string> = { 0: '未支付', 1: '模拟支付', 2: '微信支付', 3: '余额支付' }
/** 支付单状态文案(1待支付 2成功 3失败 4已退款) */
const paymentStatusLabel: Record<number, string> = { 1: '待支付', 2: '成功', 3: '失败', 4: '已退款' }

const fmtTime = (s: string | null): string => (s ? s.replace('T', ' ').slice(0, 16) : '')

/** 订单详情(?no=):登录买家走带轨迹/支付记录的私有查询,否则回落公开凭单号查询 */
export default function OrderDetail() {
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const orderNo = params.get('no') ?? ''
  const token = useUserStore((s) => s.token)

  const [detail, setDetail] = useState<MyOrderDetail | null>(null)
  const [pubOrder, setPubOrder] = useState<PublicOrder | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  const load = useCallback(() => {
    if (!orderNo) {
      setError('缺少订单号')
      setLoading(false)
      return
    }
    setLoading(true)
    setError('')
    if (token) {
      getMyOrderDetail(orderNo)
        .then((d) => {
          setDetail(d)
          setPubOrder(null)
        })
        .catch(() => {
          // 私有查询失败(非本人单/单不存在):回落公开查询,匿名单也能看
          getOrderByNo(orderNo)
            .then(setPubOrder)
            .catch(() => setError('未找到该订单,请核对订单号'))
        })
        .finally(() => setLoading(false))
    } else {
      getOrderByNo(orderNo)
        .then(setPubOrder)
        .catch(() => setError('未找到该订单,请核对订单号'))
        .finally(() => setLoading(false))
    }
  }, [orderNo, token])

  useEffect(() => {
    load()
  }, [load])

  const status = detail?.status ?? pubOrder?.status
  const statusLabel = detail?.status_label ?? pubOrder?.status_label ?? ''

  if (loading) {
    return (
      <div className="page">
        <div className="topbar">
          <a className="topbar-back" onClick={() => navigate(-1)}>
            ‹
          </a>
          <div className="topbar-title">订单详情</div>
          <div style={{ width: 26 }} />
        </div>
        <div style={{ padding: 16, display: 'flex', flexDirection: 'column', gap: 10 }}>
          <Skeleton animated style={{ '--height': 90, '--border-radius': 12 } as never} />
          <Skeleton animated style={{ '--height': 140, '--border-radius': 12 } as never} />
        </div>
      </div>
    )
  }

  if (error || (!detail && !pubOrder)) {
    return (
      <div className="page">
        <div className="topbar">
          <a className="topbar-back" onClick={() => navigate(-1)}>
            ‹
          </a>
          <div className="topbar-title">订单详情</div>
          <div style={{ width: 26 }} />
        </div>
        <div className="empty-tip">
          {error || '订单加载失败'}
          <div style={{ marginTop: 12 }}>
            <Button color="primary" fill="outline" size="small" onClick={load}>
              重新加载
            </Button>
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className="page" style={{ paddingBottom: (status === 1 || status === 3) ? 84 : 24 }}>
      <div className="topbar">
        <a className="topbar-back" onClick={() => navigate(-1)}>
          ‹
        </a>
        <div className="topbar-title">订单详情</div>
        <div style={{ width: 26 }} />
      </div>

      <div style={{ padding: '10px 12px 0' }}>
        {/* 状态大字 + 订单号 + 支付截止提示 */}
        <div
          className="card"
          style={{ background: 'linear-gradient(135deg, var(--brand-600) 0%, var(--brand-800) 100%)', color: '#fff' }}
        >
          <div style={{ display: 'flex', alignItems: 'center' }}>
            <span style={{ fontSize: 20, fontWeight: 800 }}>{statusLabel || '订单详情'}</span>
            <div style={{ flex: 1 }} />
            <Tag color={orderStatusColor[status ?? 0] ?? 'default'} fill="outline">
              {statusLabel}
            </Tag>
          </div>
          <div style={{ fontSize: 13, color: 'rgba(255,255,255,.75)', marginTop: 6, letterSpacing: 0.5 }}>{orderNo}</div>
          {detail?.status === 1 && detail.expire_at && (
            <div style={{ fontSize: 12.5, color: 'rgba(255,255,255,.85)', marginTop: 8 }}>
              请在 {fmtTime(detail.expire_at)} 前完成支付,超时订单将自动关闭
            </div>
          )}
          {detail?.close_reason && (
            <div style={{ fontSize: 12.5, color: 'rgba(255,255,255,.85)', marginTop: 8 }}>关闭原因:{detail.close_reason}</div>
          )}
        </div>

        {/* 轨迹(登录买家私有查询才有;公开回落无轨迹)。按后端正序展示,最新一条高亮 */}
        {detail && detail.tracks.length > 0 && (
          <div className="card">
            <div className="card-title">订单轨迹</div>
            <div style={{ display: 'flex', flexDirection: 'column' }}>
              {detail.tracks.map((t, i) => {
                const last = i === detail.tracks.length - 1
                return (
                  <div key={i} style={{ display: 'flex', gap: 12 }}>
                    <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center' }}>
                      <div
                        style={{
                          width: 8,
                          height: 8,
                          borderRadius: '50%',
                          marginTop: 6,
                          flexShrink: 0,
                          background: last ? 'var(--brand-500)' : 'var(--ink-3)',
                        }}
                      />
                      {!last && <div style={{ width: 1.5, flex: 1, minHeight: 16, background: 'var(--line)' }} />}
                    </div>
                    <div style={{ flex: 1, paddingBottom: last ? 0 : 16 }}>
                      <div style={{ fontSize: 13.5, color: last ? 'var(--ink)' : 'var(--ink-2)', fontWeight: last ? 600 : 400 }}>
                        {t.content}
                      </div>
                      <div style={{ fontSize: 12, color: 'var(--ink-3)', marginTop: 2 }}>{fmtTime(t.created_at)}</div>
                    </div>
                  </div>
                )
              })}
            </div>
          </div>
        )}

        {/* 商品明细 */}
        <div className="card">
          <div className="card-title">商品明细</div>
          {(detail?.items ?? pubOrder?.items ?? []).map((it, i) => (
            <div key={i} style={{ display: 'flex', alignItems: 'center', padding: '5px 0', fontSize: 14, color: 'var(--ink)' }}>
              <span style={{ flex: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                {it.product_name}
                {it.spec && <span style={{ color: 'var(--ink-3)', fontSize: 12 }}>({it.spec})</span>}
              </span>
              <span style={{ color: 'var(--ink-3)', margin: '0 8px', fontSize: 12 }}>¥{Number(it.unit_price).toFixed(2)} ×{Number(it.quantity)}</span>
              <span style={{ fontWeight: 600, minWidth: 70, textAlign: 'right' }}>¥{Number(it.amount).toFixed(2)}</span>
            </div>
          ))}
          <div style={{ textAlign: 'right', marginTop: 10, paddingTop: 10, borderTop: '1px dashed var(--line)', fontSize: 13.5 }}>
            {detail && (
              <div style={{ color: 'var(--ink-2)' }}>
                共 {Number(detail.total_quantity)} 件 · 商品合计 ¥{(Number(detail.total_amount) + Number(detail.discount_amount)).toFixed(2)}
              </div>
            )}
            {detail && Number(detail.discount_amount) > 0 && (
              <div style={{ marginTop: 4, color: 'var(--accent)' }}>
                优惠券抵扣 <span style={{ fontWeight: 700 }}>-¥{Number(detail.discount_amount).toFixed(2)}</span>
                {detail.coupon_no && <span style={{ color: 'var(--ink-3)', fontSize: 12, marginLeft: 6 }}>({detail.coupon_no})</span>}
              </div>
            )}
            <div style={{ marginTop: 6 }}>
              应付 <span className="price" style={{ fontSize: 22 }}>¥{Number(detail?.total_amount ?? pubOrder?.total_amount ?? 0).toFixed(2)}</span>
            </div>
          </div>
        </div>

        {/* 收货信息(公开回落接口无收货人字段,仅登录详情展示) */}
        {detail && (
          <div className="card">
            <div className="card-title">收货信息</div>
            <div style={{ fontSize: 14, color: 'var(--ink)', lineHeight: 1.8 }}>
              <div>
                {detail.contact_name} {detail.contact_phone}
              </div>
              <div style={{ color: 'var(--ink-2)', fontSize: 13 }}>{detail.address}</div>
              {detail.remark && <div style={{ color: 'var(--ink-3)', fontSize: 12.5, marginTop: 4 }}>备注:{detail.remark}</div>}
            </div>
          </div>
        )}

        {/* 支付 / 物流信息 */}
        {detail && (detail.pay_at || detail.shipping_company) && (
          <div className="card">
            <div className="card-title">支付与物流</div>
            <div style={{ fontSize: 13.5, color: 'var(--ink-2)', lineHeight: 2 }}>
              {detail.pay_at && (
                <div>
                  支付方式:{payChannelLabel[detail.pay_channel] ?? '其他'} · {fmtTime(detail.pay_at)}
                </div>
              )}
              {detail.shipping_company && (
                <div>
                  物流公司:{detail.shipping_company}
                  {detail.tracking_no && <span style={{ marginLeft: 8 }}>单号:{detail.tracking_no}</span>}
                </div>
              )}
              {detail.ship_at && <div>发货时间:{fmtTime(detail.ship_at)}</div>}
              {detail.complete_at && <div>完成时间:{fmtTime(detail.complete_at)}</div>}
            </div>
          </div>
        )}

        {/* 支付单记录 */}
        {detail && detail.payments.length > 0 && (
          <div className="card">
            <div className="card-title">支付记录</div>
            {detail.payments.map((p, i) => (
              <div key={i} style={{ display: 'flex', alignItems: 'center', padding: '6px 0', fontSize: 13, color: 'var(--ink-2)' }}>
                <span style={{ flex: 1 }}>
                  {p.payment_no}
                  <span style={{ color: 'var(--ink-3)', fontSize: 12, marginLeft: 6 }}>{payChannelLabel[p.channel] ?? '其他'}</span>
                </span>
                <span style={{ color: p.status === 2 ? 'var(--adm-color-success)' : 'var(--ink-3)', marginRight: 10 }}>
                  {paymentStatusLabel[p.status] ?? '未知'}
                </span>
                <span style={{ fontWeight: 600, color: 'var(--ink)' }}>¥{Number(p.amount).toFixed(2)}</span>
              </div>
            ))}
          </div>
        )}

        {/* 匿名回落视图补充:下单时间 */}
        {pubOrder && (
          <div className="card">
            <div className="card-title">订单信息</div>
            <div style={{ fontSize: 13, color: 'var(--ink-2)' }}>下单时间 {fmtTime(pubOrder.created_at)}</div>
          </div>
        )}

        {/* 底部操作:待支付→去支付/取消订单;已发货→确认收货;操作成功后全量刷新 */}
      </div>

      {(status === 1 || status === 3) && orderNo && (
        <div className="bottom-bar">
          <div style={{ flex: 1 }}>
            <OrderActionButtons orderNo={orderNo} status={status} onDone={load} />
          </div>
        </div>
      )}
    </div>
  )
}
