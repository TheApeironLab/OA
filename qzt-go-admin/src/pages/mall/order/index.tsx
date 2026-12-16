import ResizableDrawer from '../../../components/ResizableDrawer'
import { useRef, useState } from 'react'
import { App, Button, Descriptions, Popconfirm, Space, Table, Tag, Timeline } from 'antd'
import { ProTable, type ActionType, type ProColumns, ModalForm, ProFormSelect, ProFormText, ProFormTextArea } from '@ant-design/pro-components'
import Auth from '../../../components/Auth'
import { listMallOrders, getMallOrder, markPaidMallOrder, shipMallOrder, cancelMallOrder, listMallOrderTracks, generateMallSalesOrder } from '../../../services/mall'
import { listEnabledWarehouses } from '../../../services/psi'
import { MALL_STATUS_TEXT, PAY_CHANNEL_TEXT, type MallOrder, type MallOrderDetail, type MallOrderStatus, type MallOrderTrack } from '../../../types/mall'
import { pageIndexColumn } from '../../../components/IndexTag'

const statusColor: Record<MallOrderStatus, string> = { 1: 'warning', 2: 'processing', 3: 'cyan', 4: 'success', 5: 'default', 6: 'default' }

interface ShipFormValues { shipping_company: string; tracking_no: string }
interface CancelFormValues { reason?: string }

/** 商城订单管理:列表 + 详情抽屉(确认收款/发货/取消/轨迹/生成销售单)。商品维护走现有 CRM 产品管理页。 */
export default function MallOrderPage() {
  const { message } = App.useApp()
  const actionRef = useRef<ActionType>(null)
  const [detail, setDetail] = useState<MallOrderDetail | null>(null)
  const [tracks, setTracks] = useState<MallOrderTrack[]>([])
  const [detailOpen, setDetailOpen] = useState(false)
  const [genOpen, setGenOpen] = useState(false)
  const [shipTarget, setShipTarget] = useState<MallOrder | null>(null)
  const [cancelTarget, setCancelTarget] = useState<MallOrder | null>(null)
  const [warehouses, setWarehouses] = useState<{ label: string; value: number }[]>([])

  const loadDetail = async (id: number) => {
    const [d, t] = await Promise.all([
      getMallOrder(id),
      listMallOrderTracks(id).catch(() => [] as MallOrderTrack[]),
    ])
    setDetail(d)
    setTracks(t)
    setDetailOpen(true)
  }

  /** 操作成功后刷新列表;详情抽屉开着则同步刷新 */
  const refreshAfterAction = (record: MallOrder) => {
    actionRef.current?.reload()
    if (detail?.id === record.id) loadDetail(record.id)
  }

  const handleMarkPaid = async (record: MallOrder) => {
    await markPaidMallOrder(record.id)
    message.success('已确认收款,销售单已自动生成')
    refreshAfterAction(record)
  }

  const openGenerate = async () => {
    if (warehouses.length === 0) {
      const list = await listEnabledWarehouses()
      setWarehouses(list.map((w) => ({ label: w.name, value: w.id })))
    }
    setGenOpen(true)
  }

  const columns: ProColumns<MallOrder>[] = [
    pageIndexColumn({ width: 60 }),
    { title: '订单号', dataIndex: 'order_no', width: 200, render: (_, r) => <a onClick={() => loadDetail(r.id)}>{r.order_no}</a> },
    { title: '收货人', dataIndex: 'contact_name', width: 100, search: false },
    { title: '联系电话', dataIndex: 'contact_phone', width: 130 },
    {
      title: '状态', dataIndex: 'status', width: 90, valueType: 'select',
      valueEnum: Object.fromEntries(Object.entries(MALL_STATUS_TEXT).map(([k, v]) => [k, { text: v }])),
      render: (_, r) => <Tag color={statusColor[r.status]}>{MALL_STATUS_TEXT[r.status]}</Tag>,
    },
    {
      title: '金额', dataIndex: 'total_amount', width: 110, search: false,
      render: (_, r) => <span style={{ fontWeight: 600 }}>¥{Number(r.total_amount).toFixed(2)}</span>,
    },
    { title: '数量', dataIndex: 'total_quantity', width: 80, search: false },
    {
      title: '关联销售单', dataIndex: 'psi_order_id', width: 110, search: false,
      render: (_, r) => (r.psi_order_id ? <Tag color="blue">已生成</Tag> : <Tag>未生成</Tag>),
    },
    { title: '下单时间', dataIndex: 'created_at', valueType: 'dateTime', width: 160, search: false },
    {
      title: '操作', valueType: 'option', width: 220,
      render: (_, record) => (
        <Space>
          <Button type="link" size="small" onClick={() => loadDetail(record.id)}>详情</Button>
          {record.status === 1 && (
            <Auth perm="mall:order:mark-paid">
              <Popconfirm title="确认已收到线下付款?" description="确认后订单变为已支付,并自动生成 PSI 销售单" okText="确认收款" cancelText="再想想"
                onConfirm={() => handleMarkPaid(record)}>
                <Button type="link" size="small">确认收款</Button>
              </Popconfirm>
            </Auth>
          )}
          {record.status === 2 && (
            <Auth perm="mall:order:ship">
              <Button type="link" size="small" onClick={() => setShipTarget(record)}>发货</Button>
            </Auth>
          )}
          {record.status === 1 && (
            <Auth perm="mall:order:cancel">
              <Button type="link" size="small" danger onClick={() => setCancelTarget(record)}>取消订单</Button>
            </Auth>
          )}
        </Space>
      ),
    },
  ]

  return (
    <>
      <ProTable<MallOrder>
        rowKey="id"
        actionRef={actionRef}
        columns={columns}
        scroll={{ x: 'max-content' }}
        request={async (params) => {
          const { current, pageSize, ...rest } = params
          const data = await listMallOrders({ page: current || 1, page_size: pageSize || 10, ...rest })
          return { data: data.list, total: data.total, success: true }
        }}
        headerTitle="商城订单"
      />

      <ResizableDrawer drawerKey="mall/order" title={`订单详情 ${detail?.order_no ?? ''}`} width={760} open={detailOpen} onClose={() => setDetailOpen(false)}>
        {detail && (
          <>
            <Descriptions column={2} size="small" bordered>
              <Descriptions.Item label="状态" span={1}>
                <Tag color={statusColor[detail.status]}>{detail.status_label}</Tag>
              </Descriptions.Item>
              <Descriptions.Item label="下单时间">{detail.created_at}</Descriptions.Item>
              <Descriptions.Item label="买家">
                {detail.user_id > 0 ? `买家ID ${detail.user_id}` : '匿名下单'}
              </Descriptions.Item>
              <Descriptions.Item label="支付信息">
                {detail.pay_channel > 0
                  ? `${PAY_CHANNEL_TEXT[detail.pay_channel] ?? '未知'}${detail.pay_at ? ` · ${detail.pay_at}` : ''}`
                  : '未支付'}
              </Descriptions.Item>
              {detail.status === 1 && detail.expire_at && (
                <Descriptions.Item label="支付截止" span={2}>{detail.expire_at}</Descriptions.Item>
              )}
              <Descriptions.Item label="收货人">{detail.contact_name}</Descriptions.Item>
              <Descriptions.Item label="联系电话">{detail.contact_phone}</Descriptions.Item>
              <Descriptions.Item label="收货地址" span={2}>{detail.address}</Descriptions.Item>
              <Descriptions.Item label="关联客户">{detail.customer_name || '—'}</Descriptions.Item>
              <Descriptions.Item label="关联销售单">{detail.sales_order_no || '未生成'}</Descriptions.Item>
              <Descriptions.Item label="总金额"><b>¥{Number(detail.total_amount).toFixed(2)}</b></Descriptions.Item>
              <Descriptions.Item label="总数量">{Number(detail.total_quantity)}</Descriptions.Item>
              {detail.ship_at && (
                <Descriptions.Item label="物流信息" span={2}>
                  {detail.shipping_company || '—'} · {detail.tracking_no || '—'}(发货于 {detail.ship_at})
                </Descriptions.Item>
              )}
              {detail.complete_at && (
                <Descriptions.Item label="完成时间" span={2}>{detail.complete_at}</Descriptions.Item>
              )}
              {detail.close_reason && (
                <Descriptions.Item label="关闭原因" span={2}>{detail.close_reason}</Descriptions.Item>
              )}
              {detail.remark && <Descriptions.Item label="备注" span={2}>{detail.remark}</Descriptions.Item>}
            </Descriptions>

            <div style={{ margin: '16px 0 8px', fontWeight: 600 }}>商品明细</div>
            <Table<MallOrderDetail['items'][number]> rowKey="id" size="small" pagination={false}
              dataSource={detail.items}
              columns={[
                { title: '商品', dataIndex: 'product_name' },
                { title: '规格', dataIndex: 'spec', width: 110, render: (v) => v || '默认规格' },
                { title: '单价', dataIndex: 'unit_price', width: 100, render: (v) => `¥${Number(v).toFixed(2)}` },
                { title: '数量', dataIndex: 'quantity', width: 80, render: (v) => Number(v) },
                { title: '金额', dataIndex: 'amount', width: 110, render: (v) => `¥${Number(v).toFixed(2)}` },
              ]} />

            {tracks.length > 0 && (
              <>
                <div style={{ margin: '16px 0 8px', fontWeight: 600 }}>订单轨迹</div>
                <Timeline
                  items={tracks.map((t) => ({
                    children: (
                      <>
                        <div>{t.content}</div>
                        <div style={{ color: 'var(--ant-color-text-tertiary, #999)', fontSize: 12 }}>{t.created_at}</div>
                      </>
                    ),
                  }))}
                />
              </>
            )}

            {[2, 3, 4].includes(detail.status) && !detail.psi_order_id && (
              <Space style={{ marginTop: 16 }}>
                <Auth perm="mall:order:generate">
                  <Button type="primary" onClick={openGenerate}>生成销售单</Button>
                </Auth>
              </Space>
            )}
          </>
        )}
      </ResizableDrawer>

      <ModalForm<ShipFormValues>
        key={`ship-${shipTarget?.id ?? 0}`}
        title={`订单发货:${shipTarget?.order_no ?? ''}`}
        open={!!shipTarget}
        onOpenChange={(open) => { if (!open) setShipTarget(null) }}
        modalProps={{ destroyOnHidden: true }}
        onFinish={async (values) => {
          if (!shipTarget) return false
          await shipMallOrder(shipTarget.id, {
            shipping_company: values.shipping_company.trim(),
            tracking_no: values.tracking_no.trim(),
          })
          message.success('已发货')
          const target = shipTarget
          setShipTarget(null)
          refreshAfterAction(target)
          return true
        }}
      >
        <ProFormText name="shipping_company" label="物流公司" rules={[{ required: true, message: '请填写物流公司' }]} />
        <ProFormText name="tracking_no" label="物流单号" rules={[{ required: true, message: '请填写物流单号' }]} />
      </ModalForm>

      <ModalForm<CancelFormValues>
        key={`cancel-${cancelTarget?.id ?? 0}`}
        title={`取消订单:${cancelTarget?.order_no ?? ''}`}
        open={!!cancelTarget}
        onOpenChange={(open) => { if (!open) setCancelTarget(null) }}
        modalProps={{ destroyOnHidden: true }}
        onFinish={async (values) => {
          if (!cancelTarget) return false
          await cancelMallOrder(cancelTarget.id, values.reason?.trim() || undefined)
          message.success('订单已取消,优惠券已回退')
          const target = cancelTarget
          setCancelTarget(null)
          refreshAfterAction(target)
          return true
        }}
      >
        <ProFormTextArea name="reason" label="取消原因" placeholder="选填,将记录到订单" fieldProps={{ rows: 3, maxLength: 200, showCount: true }} />
      </ModalForm>

      <ModalForm<{ warehouse_id: number }>
        title="生成 PSI 销售单"
        open={genOpen}
        onOpenChange={setGenOpen}
        modalProps={{ destroyOnHidden: true }}
        onFinish={async (values) => {
          if (!detail) return false
          const res = await generateMallSalesOrder(detail.id, values.warehouse_id)
          message.success(`销售单 ${res.sales_order_no} 已生成`)
          setGenOpen(false)
          actionRef.current?.reload()
          loadDetail(detail.id)
          return true
        }}
      >
        <ProFormSelect name="warehouse_id" label="出库仓库" rules={[{ required: true, message: '请选择仓库' }]}
          request={async () => warehouses} />
      </ModalForm>
    </>
  )
}
