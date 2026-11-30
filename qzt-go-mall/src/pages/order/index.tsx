import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Button, PullToRefresh, Skeleton, Tabs, Tag } from 'antd-mobile'
import { listMyOrders } from '../../services/mall'
import { useUserStore } from '../../stores/user'
import type { MyOrder } from '../../types/mall'
import { OrderActionButtons, orderStatusColor } from './orderActions'

const PAGE_SIZE = 10

/** Tabs 与订单 status 的映射(null=全部) */
const tabStatus: { key: string; title: string; status?: number }[] = [
  { key: 'all', title: '全部' },
  { key: 'pending', title: '待支付', status: 1 },
  { key: 'paid', title: '已支付', status: 2 },
  { key: 'shipped', title: '已发货', status: 3 },
  { key: 'done', title: '已完成', status: 4 },
]

/** 我的订单:状态 Tabs + 订单卡片(去支付/取消订单/确认收货),下拉刷新 + 加载更多 */
export default function MyOrders() {
  const navigate = useNavigate()
  const token = useUserStore((s) => s.token)
  const [activeTab, setActiveTab] = useState('all')
  const [list, setList] = useState<MyOrder[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [loading, setLoading] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)

  const currentStatus = tabStatus.find((t) => t.key === activeTab)?.status

  const loadFirst = useCallback(
    (status?: number) => {
      setLoading(true)
      listMyOrders({ page: 1, page_size: PAGE_SIZE, status })
        .then((res) => {
          setList(res.list)
          setTotal(res.total)
          setPage(1)
        })
        .catch(() => undefined) // 拦截器已 Toast
        .finally(() => setLoading(false))
    },
    [],
  )

  useEffect(() => {
    if (token) loadFirst(currentStatus)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token, activeTab])

  if (!token) {
    return (
      <div className="page">
        <div className="topbar">
          <a className="topbar-back" onClick={() => navigate(-1)}>
            ‹
          </a>
          <div className="topbar-title">我的订单</div>
          <div style={{ width: 26 }} />
        </div>
        <div style={{ padding: '40px 12px 0', textAlign: 'center' }}>
          <div style={{ fontSize: 15, color: 'var(--ink-2)' }}>登录后可查看订单与进度</div>
          <Button
            block
            color="primary"
            size="large"
            style={{
              marginTop: 20,
              borderRadius: 999,
              background: 'linear-gradient(135deg, var(--brand-500), var(--brand-700))',
              border: 'none',
              boxShadow: '0 4px 14px rgba(15,76,129,.35)',
            }}
            onClick={() => navigate('/login', { state: { from: '/orders' } })}
          >
            登录 / 注册
          </Button>
        </div>
      </div>
    )
  }

  const loadMore = () => {
    if (loadingMore || loading || list.length >= total) return
    setLoadingMore(true)
    listMyOrders({ page: page + 1, page_size: PAGE_SIZE, status: currentStatus })
      .then((res) => {
        setList((prev) => [...prev, ...res.list])
        setTotal(res.total)
        setPage((p) => p + 1)
      })
      .catch(() => undefined)
      .finally(() => setLoadingMore(false))
  }

  /** 下拉刷新(PullToRefresh 要求返回 Promise) */
  const refresh = async () => {
    loadFirst(currentStatus)
  }

  return (
    <div className="page">
      <div className="topbar">
        <a className="topbar-back" onClick={() => navigate(-1)}>
          ‹
        </a>
        <div className="topbar-title">我的订单</div>
        <div style={{ width: 26 }} />
      </div>

      <div className="card" style={{ margin: '10px 12px 0', padding: 0, overflow: 'hidden' }}>
        <Tabs activeKey={activeTab} onChange={setActiveTab}>
          {tabStatus.map((t) => (
            <Tabs.Tab title={t.title} key={t.key} />
          ))}
        </Tabs>
      </div>

      <PullToRefresh onRefresh={refresh}>
        {loading ? (
          <div style={{ padding: '12px 12px 0', display: 'flex', flexDirection: 'column', gap: 10 }}>
            <Skeleton animated style={{ '--height': 120, '--border-radius': 12 } as never} />
            <Skeleton animated style={{ '--height': 120, '--border-radius': 12 } as never} />
          </div>
        ) : list.length === 0 ? (
          <div className="empty-tip" style={{ minHeight: 260 }}>
            暂无相关订单
            <div style={{ marginTop: 12 }}>
              <Button color="primary" fill="outline" size="small" onClick={() => navigate('/goods')}>
                去逛逛
              </Button>
            </div>
          </div>
        ) : (
          <div style={{ padding: '10px 12px 0', display: 'flex', flexDirection: 'column', gap: 10 }}>
            {list.map((o) => {
              const first = o.items[0]
              const itemCount = o.items.reduce((n, it) => n + Number(it.quantity), 0)
              return (
                <div key={o.order_no} className="card" onClick={() => navigate(`/order/detail?no=${encodeURIComponent(o.order_no)}`)}>
                  <div style={{ display: 'flex', alignItems: 'center' }}>
                    <span style={{ fontWeight: 700, fontSize: 14, color: 'var(--ink)' }}>{o.order_no}</span>
                    <div style={{ flex: 1 }} />
                    <Tag color={orderStatusColor[o.status] ?? 'default'} fill="outline">
                      {o.status_label}
                    </Tag>
                  </div>
                  <div style={{ marginTop: 8, fontSize: 13.5, color: 'var(--ink)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                    {first ? (
                      <>
                        {first.product_name}
                        {first.spec && <span style={{ color: 'var(--ink-3)', fontSize: 12 }}>({first.spec})</span>}
                        <span style={{ color: 'var(--ink-3)' }}> ×{Number(first.quantity)}</span>
                      </>
                    ) : (
                      <span style={{ color: 'var(--ink-3)' }}>(无商品明细)</span>
                    )}
                  </div>
                  {o.items.length > 1 && (
                    <div style={{ fontSize: 12, color: 'var(--ink-3)', marginTop: 3 }}>等 {o.items.length} 种商品,共 {itemCount} 件</div>
                  )}
                  <div style={{ display: 'flex', alignItems: 'center', marginTop: 10, paddingTop: 8, borderTop: '1px dashed var(--line)' }}>
                    <span style={{ fontSize: 12, color: 'var(--ink-3)' }}>
                      下单时间 {o.created_at ? o.created_at.replace('T', ' ').slice(0, 16) : ''}
                    </span>
                    <div style={{ flex: 1 }} />
                    <span style={{ fontSize: 12, color: 'var(--ink-2)' }}>应付</span>
                    <span className="price" style={{ fontSize: 17, marginLeft: 4 }}>
                      ¥{Number(o.total_amount).toFixed(2)}
                    </span>
                  </div>
                  <div onClick={(e) => e.stopPropagation()}>
                    <OrderActionButtons orderNo={o.order_no} status={o.status} onDone={refresh} />
                  </div>
                </div>
              )
            })}
            {list.length < total && (
              <div style={{ textAlign: 'center', padding: '4px 0 10px' }}>
                <Button size="small" fill="outline" loading={loadingMore} onClick={loadMore}>
                  加载更多({list.length}/{total})
                </Button>
              </div>
            )}
          </div>
        )}
      </PullToRefresh>
    </div>
  )
}
