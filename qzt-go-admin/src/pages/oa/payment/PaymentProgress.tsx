import { Tag, Timeline, Typography, type TimelineProps } from 'antd'
import dayjs from 'dayjs'
import type { PaymentDetail } from '../../../services/payment'

const decisions: Record<string, string> = {
  APPROVE: '已通过',
  REJECT: '已驳回',
  RETURN_BACK: '已退回',
  APPROVING: '待审批',
  PENDING: '待审批',
}

export default function PaymentProgress({ row }: { row: PaymentDetail }) {
  const items: NonNullable<TimelineProps['items']> = []
  function addStep(title: string, status: string, color: string, time?: string | null, note?: string) {
    items.push({
      color,
      children: <>
        <div style={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 8 }}>
          <Typography.Text strong>{title}</Typography.Text>
          {status && <Tag color={color === 'gray' ? 'default' : color}>{status}</Tag>}
          <Typography.Text type="secondary" style={{ marginInlineStart: 'auto', fontSize: 12 }}>{time}</Typography.Text>
        </div>
        {note && <div style={{ marginTop: 4, whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>
          <Typography.Text type="secondary">{note}</Typography.Text>
        </div>}
      </>,
    })
  }

  if (!row.submissions.length) {
    addStep('草稿', '未提交', 'gray', row.created_at)
  }
  for (const submission of [...row.submissions].reverse()) {
    addStep('发起申请 · ' + (row.applicant_name || '#' + row.applicant_id), '已提交', 'green',
      dayjs(submission.created_at).format('YYYY-MM-DD HH:mm:ss'))
    for (const step of row.approval_steps) {
      if (step.instance_id !== submission.instance_id) {
        continue
      }
      let color = 'blue'
      if (step.result === 'APPROVE') {
        color = 'green'
      } else if (step.result === 'REJECT' || step.result === 'RETURN_BACK') {
        color = 'red'
      }
      addStep([step.node_name, step.approver].filter(Boolean).join(' · '), decisions[step.result] ?? step.result,
        color, step.handled_at, step.comment)
    }
  }

  if (row.approval_status === 'REVOKED') {
    addStep('申请人撤回', '已撤回', 'gray')
  }
  if (row.approval_status === 'APPROVED') {
    if (row.paid_by) {
      addStep('出纳付款 · ' + (row.cashier_name || '#' + row.paid_by), '已付款', 'green', row.paid_date,
        row.receipt_no && '银行回单编号 ' + row.receipt_no)
    }
    if (row.settlement_status === 'RETURNED') {
      addStep('付款退回 · ' + (row.return_operator || '#' + row.return_by), '已退回', 'red', row.return_date, row.return_reason)
    } else if (row.settlement_status === 'PAID') {
      addStep('流程结束', '', 'green')
    } else {
      addStep('出纳付款', '待付款', 'blue', null, '等待出纳登记付款')
      addStep('流程结束', '', 'gray')
    }
  }

  return <section>
    <Typography.Title level={5} style={{ marginBottom: 20 }}>审批及付款进度</Typography.Title>
    <Timeline items={items} style={{ marginInlineStart: 5 }} />
  </section>
}
