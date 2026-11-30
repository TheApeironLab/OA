import { useState } from 'react'
import { Button, Dialog, Toast } from 'antd-mobile'
import { cancelOrder, confirmOrder, payOrderMock } from '../../services/mall'

/** 订单状态 → 标签色(1待支付 2已支付 3已发货 4已完成 5已取消 6已关闭) */
export const orderStatusColor: Record<number, string> = {
  1: 'warning',
  2: 'primary',
  3: 'success',
  4: 'default',
  5: 'default',
  6: 'default',
}

interface OrderActionProps {
  orderNo: string
  status: number
  /** 操作成功后回调(列表刷新/详情全量刷新) */
  onDone: () => void
}

/** 订单自助操作按钮组(列表/详情共用):待支付→去支付+取消订单;已发货→确认收货 */
export function OrderActionButtons({ orderNo, status, onDone }: OrderActionProps) {
  const [acting, setActing] = useState(false)

  const run = async (fn: () => Promise<unknown>, successText: string) => {
    setActing(true)
    try {
      await fn()
      Toast.show({ content: successText })
      onDone()
    } catch {
      // 拦截器已 Toast(状态已变化/不可操作等)
    } finally {
      setActing(false)
    }
  }

  if (status === 1) {
    return (
      <div style={{ display: 'flex', gap: 8, justifyContent: 'flex-end', marginTop: 10 }}>
        <Button
          size="mini"
          fill="outline"
          disabled={acting}
          style={{ borderRadius: 999 }}
          onClick={() => {
            Dialog.confirm({
              title: '取消订单',
              content: '确认取消该订单?取消后不可恢复',
              confirmText: '取消订单',
              onConfirm: () => run(() => cancelOrder(orderNo), '订单已取消'),
            })
          }}
        >
          取消订单
        </Button>
        <Button
          size="mini"
          color="primary"
          loading={acting}
          style={{
            borderRadius: 999,
            background: 'linear-gradient(135deg, var(--brand-500), var(--brand-700))',
            border: 'none',
          }}
          onClick={() => run(() => payOrderMock(orderNo), '支付成功')}
        >
          去支付
        </Button>
      </div>
    )
  }

  if (status === 3) {
    return (
      <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: 10 }}>
        <Button
          size="mini"
          color="primary"
          fill="outline"
          loading={acting}
          style={{ borderRadius: 999 }}
          onClick={() => {
            Dialog.confirm({
              title: '确认收货',
              content: '请确认已收到全部商品',
              confirmText: '确认收货',
              onConfirm: () => run(() => confirmOrder(orderNo), '确认收货成功'),
            })
          }}
        >
          确认收货
        </Button>
      </div>
    )
  }

  return null
}
