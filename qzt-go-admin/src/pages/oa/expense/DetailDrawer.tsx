import { expenseEvidenceHint } from './evidence'
import { AccountNumber } from '../../../components/ReceivingAccount'
import { getApprovalInstance } from '../../../services/approval'
import PrintButton from '../PrintButton'
import { ApprovalDetailDrawer } from '../../../components/ResizableDrawer'
import { useEffect, useState } from 'react'
import { Alert, Button, Descriptions, Space, Spin, Table, Tag } from 'antd'
import { DictTag } from '../../../components/DictSelect'
import { getExpense } from '../../../services/oa'
import { APPROVAL_STATUS_MAP, canResubmitApproval, type OaExpenseDetail } from '../../../types/oa'

import OAEvidencePanel from '../../../components/OAEvidencePanel'
import InstanceDrawer from '../../approval/InstanceDrawer'
import { useAuthStore } from '../../../stores/auth'
import { useUserStore } from '../../../stores/users'

const sectionTitleStyle = { marginTop: 24, marginBottom: 12 }

interface DetailDrawerProps {
  open: boolean
  expenseId: number | null
  onOpenChange: (open: boolean) => void
}

export default function ExpenseDetailDrawer({ open, expenseId, onOpenChange }: DetailDrawerProps) {
  const viewer = useAuthStore((s) => s.profile?.id)
  const [instance, setInstance] = useState<number | null>(null)
  const loadUsers = useUserStore((s) => s.load)
  const users = useUserStore((s) => s.users)
  const [detail, setDetail] = useState<OaExpenseDetail | null>(null)
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!open || !expenseId) return
    let active = true
    setDetail(null)
    setInstance(null)
    setLoading(true)
    void loadUsers().catch(() => undefined)
    getExpense(expenseId)
      .then((v) => { if (active) setDetail(v) })
      .catch(() => undefined)
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [open, expenseId, loadUsers])

  const e = detail?.expense
  const statusInfo = e ? APPROVAL_STATUS_MAP[e.approval_status] ?? APPROVAL_STATUS_MAP.NONE : APPROVAL_STATUS_MAP.NONE

  const columns = [
    { title: '类型', dataIndex: 'item_type', width: 120 },
    { title: '金额', dataIndex: 'amount', width: 120, render: (v: string) => `¥${Number(v).toFixed(2)}` },
    { title: '日期', dataIndex: 'occur_date', width: 120 },
    { title: '发票号', dataIndex: 'invoice_no', width: 120 },
    { title: '备注', dataIndex: 'remark' },
  ]

  return (
    <ApprovalDetailDrawer
      title="报销单详情"
      extra={e && e.id === expenseId && (
        <PrintButton title="报销单" number={e.expense_no}
          status={statusInfo.text} applicant={e.applicant_name || useUserStore.getState().nickname(e.applicant_id)}
          loadApproval={detail.approval_ids?.length ? () => getApprovalInstance(detail.approval_ids[0]) : undefined} />
      )}
      open={open}
      onClose={() => onOpenChange(false)}
      destroyOnHidden
    >
      {loading ? (
        <div style={{ textAlign: 'center', paddingTop: 80 }}>
          <Spin size="large" />
        </div>
      ) : detail && e ? (
        <>
          <Descriptions column={2} bordered size="small">
            <Descriptions.Item label="单号">{e.expense_no}</Descriptions.Item>
            <Descriptions.Item label="审批状态">
              <Tag color={statusInfo.color}>{statusInfo.text}</Tag>
            </Descriptions.Item>
            <Descriptions.Item label="标题" span={2}>{e.title}</Descriptions.Item>
            <Descriptions.Item label="报销人">{e.applicant_name || `#${e.applicant_id}`}</Descriptions.Item>
            <Descriptions.Item label="费用类型">
              <DictTag code="EXPENSE_TYPE" value={e.expense_type} />
            </Descriptions.Item>
            <Descriptions.Item label="金额">¥{Number(e.amount).toFixed(2)}</Descriptions.Item>
            <Descriptions.Item label="发生日期">{e.occur_date || '-'}</Descriptions.Item>
            <Descriptions.Item label="打款状态">
              {e.payment_status === 1 ? <Tag color="success">已打款</Tag> : <Tag>未打款</Tag>}
            </Descriptions.Item>
            <Descriptions.Item label="创建时间">{e.created_at}</Descriptions.Item>
            <Descriptions.Item label="更新时间" span={2}>{e.updated_at}</Descriptions.Item>
            {!!e.description?.trim() && (
              <Descriptions.Item label="说明" span={2}>{e.description}</Descriptions.Item>
            )}
            {detail.receiving_account && <Descriptions.Item label="收款人姓名">{detail.receiving_account.account_name || '-'}</Descriptions.Item>}
            {detail.receiving_account && <Descriptions.Item label="所属银行">{detail.receiving_account.bank_name || '-'}</Descriptions.Item>}
            {detail.receiving_account && <Descriptions.Item label="开户行">{detail.receiving_account.bank || '-'}</Descriptions.Item>}
            {detail.receiving_account && <Descriptions.Item label="银行卡号">
              <AccountNumber account={detail.receiving_account} />
            </Descriptions.Item>}
          </Descriptions>

          {detail.payment && <h3 style={sectionTitleStyle}>付款登记</h3>}
          {detail.payment && <Descriptions column={2} bordered size="small">
            <Descriptions.Item label="付款日期">{detail.payment.payment_date.slice(0, 10)}</Descriptions.Item>
            <Descriptions.Item label="记账凭证">{detail.payment.voucher_no || '-'}</Descriptions.Item>
            <Descriptions.Item label="登记出纳">{users.find((u) => u.id === detail.payment?.cashier_id)?.nickname || '#' + detail.payment.cashier_id}</Descriptions.Item>
            <Descriptions.Item label="登记时间">{detail.payment.recorded_at}</Descriptions.Item>
          </Descriptions>}

          <h3 style={sectionTitleStyle}>费用明细</h3>
          <Table
            size="small"
            rowKey="id"
            dataSource={detail.items}
            columns={columns}
            pagination={false}
            scroll={{ x: 'max-content' }}
          />
          <h3 style={sectionTitleStyle}>报销凭证</h3>
          {viewer === e.applicant_id && canResubmitApproval(e.approval_status) &&
            <Alert type="info" message={expenseEvidenceHint(e.expense_type)} style={{ marginBottom: 12 }} />}
          <OAEvidencePanel key={e.id} bizType="EXPENSE" resourceId={e.id}
            editable={viewer === e.applicant_id && canResubmitApproval(e.approval_status)} />
          {!!detail.approval_ids?.length && <>
            <h3 style={sectionTitleStyle}>审批记录</h3>
            <Space wrap>{detail.approval_ids.map((id) => (
              <Button key={id} onClick={() => setInstance(id)}>查看审批 #{id}</Button>
            ))}</Space>
            <InstanceDrawer instanceId={instance} open={!!instance} onClose={() => setInstance(null)} />
          </>}
        </>
      ) : (
        <div style={{ textAlign: 'center', paddingTop: 80, color: 'var(--ant-color-text-tertiary)' }}>无数据</div>
      )}
    </ApprovalDetailDrawer>
  )
}
