import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Button, Dialog, Skeleton, Stepper, SwipeAction } from 'antd-mobile'
import { clearServerCart, listServerCart, removeServerCartItem, updateServerCartItem } from '../../services/mall'
import { useCartStore, cartTotal } from '../../stores/cart'
import { useUserStore } from '../../stores/user'
import type { ServerCartItem } from '../../types/mall'
import { BoxIcon } from '../../components/icons'

/** 购物车行统一视图:匿名模式来自 localStorage store,登录模式来自服务端购物车 */
interface CartRow {
  key: number
  name: string
  spec: string
  price: string
  image: string
  unit: string
  quantity: number
  /** 失效项(商品下架/SKU 无效):置灰展示原因,不可结算;仅服务端模式会出现 */
  active: boolean
  inactiveReason: string
}

const toServerRow = (it: ServerCartItem): CartRow => ({
  key: it.id,
  name: it.product_name,
  spec: it.spec,
  price: it.price,
  image: it.image_url,
  unit: '件',
  quantity: Number(it.quantity),
  active: it.active,
  inactiveReason: it.inactive_reason,
})

/** 购物车:改量/左滑删除/清空,底部合计与去结算。登录后数据源切到服务端购物车,匿名继续 localStorage */
export default function Cart() {
  const navigate = useNavigate()
  const token = useUserStore((s) => s.token)
  const { items, setQuantity, remove, clear } = useCartStore()

  // 服务端模式(登录):本地 state 承载增删改量,操作同步后端
  const [serverRows, setServerRows] = useState<CartRow[]>([])
  const [serverLoading, setServerLoading] = useState(false)

  const loadServerCart = useCallback(() => {
    setServerLoading(true)
    listServerCart()
      .then((list) => setServerRows(list.map(toServerRow)))
      .catch(() => undefined) // 拦截器已 Toast
      .finally(() => setServerLoading(false))
  }, [])

  useEffect(() => {
    if (token) loadServerCart()
  }, [token, loadServerCart])

  const guestRows: CartRow[] = items.map((it) => ({
    key: it.skuId,
    name: it.name,
    spec: it.spec,
    price: it.price,
    image: it.image,
    unit: it.unit,
    quantity: it.quantity,
    active: true,
    inactiveReason: '',
  }))
  const rows = token ? serverRows : guestRows
  const total = token
    ? serverRows.filter((r) => r.active).reduce((s, r) => s + Number(r.price) * r.quantity, 0)
    : cartTotal(items)
  const hasSettleable = rows.some((r) => r.active)

  /** 服务端模式改量:本地即时生效,数量 0 视为删除 */
  const changeServerQty = (row: CartRow, qty: number) => {
    setServerRows((prev) =>
      qty <= 0 ? prev.filter((r) => r.key !== row.key) : prev.map((r) => (r.key === row.key ? { ...r, quantity: qty } : r)),
    )
    const req = qty <= 0 ? removeServerCartItem(row.key) : updateServerCartItem(row.key, qty)
    req.catch(() => loadServerCart()) // 失败回拉服务端真相
  }

  const removeServerRow = (row: CartRow) => {
    setServerRows((prev) => prev.filter((r) => r.key !== row.key))
    removeServerCartItem(row.key).catch(() => loadServerCart())
  }

  const clearServerRows = () => {
    setServerRows([])
    clearServerCart().catch(() => loadServerCart())
  }

  const changeQty = (row: CartRow, qty: number) => {
    if (token) changeServerQty(row, qty)
    else setQuantity(row.key, qty)
  }

  const removeRow = (row: CartRow) => {
    if (token) removeServerRow(row)
    else remove(row.key)
  }

  const clearAll = () => {
    if (token) clearServerRows()
    else clear()
  }

  return (
    <div className="page" style={{ paddingBottom: rows.length > 0 ? 84 : 24 }}>
      <div className="topbar">
        <a className="topbar-back" onClick={() => navigate(-1)}>
          ‹
        </a>
        <div className="topbar-title">购物车</div>
        {rows.length > 0 ? (
          <a
            onClick={() =>
              Dialog.confirm({
                title: '清空购物车',
                content: '确认清空购物车中的全部商品?',
                confirmText: '清空',
                onConfirm: clearAll,
              })
            }
            style={{ fontSize: 13, color: 'var(--adm-color-danger)', cursor: 'pointer' }}
          >
            清空
          </a>
        ) : (
          <div style={{ width: 26 }} />
        )}
      </div>

      {rows.length === 0 ? (
        serverLoading ? (
          <div style={{ padding: '14px 12px', display: 'flex', flexDirection: 'column', gap: 10 }}>
            <Skeleton animated style={{ '--height': 90, '--border-radius': 12 } as never} />
            <Skeleton animated style={{ '--height': 90, '--border-radius': 12 } as never} />
          </div>
        ) : (
          <div className="empty-tip">
            购物车是空的
            <div style={{ marginTop: 12 }}>
              <Button color="primary" fill="outline" size="small" onClick={() => navigate('/goods')}>
                去逛逛
              </Button>
            </div>
          </div>
        )
      ) : (
        <div style={{ padding: '10px 12px 0', display: 'flex', flexDirection: 'column', gap: 10 }}>
          {rows.map((it) => (
            <SwipeAction
              key={it.key}
              rightActions={[
                {
                  key: 'delete',
                  text: '删除',
                  color: 'danger',
                  onClick: () => removeRow(it),
                },
              ]}
            >
              <div className="card" style={{ display: 'flex', alignItems: 'center', gap: 12, opacity: it.active ? 1 : 0.55 }}>
                <div
                  style={{
                    width: 64,
                    height: 64,
                    borderRadius: 10,
                    background: '#eef1f6',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    overflow: 'hidden',
                    flexShrink: 0,
                  }}
                >
                  {it.image ? (
                    <img src={it.image} alt={it.name} style={{ width: '100%', height: '100%', objectFit: 'cover' }} />
                  ) : (
                    <BoxIcon size={26} />
                  )}
                </div>
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div
                    style={{
                      fontSize: 14,
                      fontWeight: 600,
                      color: 'var(--ink)',
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                      whiteSpace: 'nowrap',
                    }}
                  >
                    {it.name}
                  </div>
                  <div style={{ fontSize: 12, color: 'var(--ink-3)', marginTop: 3 }}>
                    {it.spec ? `${it.spec} · ` : ''}¥{Number(it.price).toFixed(2)} / {it.unit || '件'}
                  </div>
                  {!it.active && (
                    <div style={{ fontSize: 12, color: 'var(--adm-color-danger)', marginTop: 3 }}>
                      {it.inactiveReason || '商品已失效,不可结算'}
                    </div>
                  )}
                  <div style={{ display: 'flex', alignItems: 'center', marginTop: 8 }}>
                    <span className="price" style={{ fontSize: 15 }}>
                      &yen;{(Number(it.price) * it.quantity).toFixed(2)}
                    </span>
                    <div style={{ flex: 1 }} />
                    {it.active ? (
                      <Stepper min={0} max={999} value={it.quantity} onChange={(v) => changeQty(it, v)} />
                    ) : (
                      <span style={{ fontSize: 12, color: 'var(--ink-3)' }}>×{it.quantity}</span>
                    )}
                  </div>
                </div>
              </div>
            </SwipeAction>
          ))}
          {token && !hasSettleable && (
            <div style={{ textAlign: 'center', fontSize: 12, color: 'var(--ink-3)', padding: '2px 0' }}>
              全部商品已失效,删除后可重新加购
            </div>
          )}
        </div>
      )}

      {rows.length > 0 && (
        <div className="bottom-bar">
          <span style={{ fontSize: 13, color: 'var(--ink-2)' }}>合计</span>
          <span className="price" style={{ fontSize: 22, margin: '0 6px 0 6px' }}>
            ¥{total.toFixed(2)}
          </span>
          <div style={{ flex: 1 }} />
          <Button
            color="primary"
            disabled={!hasSettleable}
            style={{
              borderRadius: 999,
              minWidth: 128,
              background: hasSettleable ? 'linear-gradient(135deg, var(--brand-500), var(--brand-700))' : undefined,
              border: 'none',
              boxShadow: hasSettleable ? '0 4px 14px rgba(15,76,129,.35)' : undefined,
            }}
            onClick={() => navigate('/checkout')}
          >
            去结算
          </Button>
        </div>
      )}
    </div>
  )
}
