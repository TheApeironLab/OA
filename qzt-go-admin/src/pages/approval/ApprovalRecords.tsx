import type { ReactNode } from 'react'
import { Empty, Tag, Timeline, Typography } from 'antd'
import { useUserStore } from '../../stores/users'
import type { ApprovalInstanceDetail } from '../../types/approval'
import { RESULT_TAG } from './recordResults'

export default function ApprovalRecords({ detail }: { detail: ApprovalInstanceDetail }) {
  const submitter = useUserStore(s => s.nickname(detail.submitter_id))
  // 审批记录时间线:以「提交审批」为起点,追加每条审批操作(通过/驳回)。
  // 避免审批中的实例因暂无操作记录而显示「暂无审批记录」,看起来像异常。
  const recordItems: { color: string; children: ReactNode }[] = []
  if (detail.submit_time) {
    recordItems.push({
      color: 'blue',
      children: (
        <>
          <div>提交审批 · {detail.submitter_name || submitter}</div>
          <Typography.Text type="secondary">{detail.submit_time}</Typography.Text>
        </>
      ),
    })
  }
  ;(detail.records || []).forEach((r) => {
    const tag = RESULT_TAG[r.result]
    recordItems.push({
      color: r.result === 'REJECT' ? 'red' : r.result === 'TRANSFER' || r.result === 'DELEGATE' ? 'gray' : 'green',
      children: (
        <>
          <div>
            {r.node_name || '审批'}{r.approver_name && ' · ' + r.approver_name}{' '}
            {r.node_round > 1 && <Typography.Text type="secondary">（第 {r.node_round} 轮）</Typography.Text>}
            {tag ? <Tag color={tag.color}>{tag.text}</Tag> : <Tag>{r.result}</Tag>}
          </div>
          {r.comment ? <div>意见:{r.comment}</div> : null}
          <Typography.Text type="secondary">{r.created_at}</Typography.Text>
        </>
      ),
    })
  })

  return recordItems.length > 0 ? (
    <Timeline items={recordItems} />
  ) : (
    <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无审批记录" />
  )
}
