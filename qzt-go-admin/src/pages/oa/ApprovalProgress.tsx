import { useEffect, useState } from 'react'
import { Alert, Collapse, Spin, Tag, Typography } from 'antd'
import { getApprovalInstance, getInstanceGraph } from '../../services/approval'
import { useUserStore } from '../../stores/users'
import type { ApprovalInstanceDetail, ApprovalInstanceGraph } from '../../types/approval'
import ApprovalRecords from '../approval/ApprovalRecords'
import InstanceGraph from '../approval/InstanceGraph'

interface IProgressProps {
  instanceId?: number
  isDraft?: boolean
}

export default function ApprovalProgress({ instanceId, isDraft }: IProgressProps) {
  const [detail, setDetail] = useState<ApprovalInstanceDetail | null>(null)
  const [graph, setGraph] = useState<ApprovalInstanceGraph | null>(null)
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState('')
  const users = useUserStore(s => s.users)

  useEffect(() => {
    let isActive = true
    setDetail(null)
    setGraph(null)
    setError('')
    setIsLoading(true)
    if (!instanceId || isDraft) {
      setIsLoading(false)
      return
    }
    Promise.allSettled([getApprovalInstance(instanceId), getInstanceGraph(instanceId)]).then(([approval, trajectory]) => {
      if (!isActive) {
        return
      }
      if (approval.status === 'fulfilled') {
        setDetail(approval.value)
      }
      if (trajectory.status === 'fulfilled') {
        setGraph(trajectory.value)
      }
      if (approval.status === 'rejected' || trajectory.status === 'rejected') {
        setError('审批进度未完整加载，请重新打开详情重试')
      }
      setIsLoading(false)
    })
    return () => { isActive = false }
  }, [instanceId, isDraft])

  if (isDraft) {
    return <p style={{ marginTop: 24 }}>尚未提交，暂无审批记录</p>
  }

  return (
    <section style={{ marginTop: 24 }}>
      <Typography.Title level={5}>审批进度</Typography.Title>
      {isLoading && <Spin size="small" />}
      {error && <Alert type="warning" message={error} />}
      {!error && !isLoading && !detail && !graph && <Typography.Text type="secondary">暂无可查看的审批记录</Typography.Text>}
      {graph && (
        <Collapse ghost defaultActiveKey={['graph']} items={[
          { key: 'graph', label: '流程轨迹图', children: <InstanceGraph graph={graph} /> },
        ]} />
      )}
      {detail && <>
        <Typography.Title level={5} style={{ marginTop: 16 }}>审批记录 #{detail.id}</Typography.Title>
        <ApprovalRecords detail={detail} />
        {['PENDING', 'APPROVING'].includes(detail.approval_status) && detail.tasks?.map(task => {
          if (task.type === 'CC' || !['PENDING', 'APPROVING'].includes(task.status || '')) {
            return null
          }
          const user = users.find(item => item.id === task.approver_id)
          return (
            <p key={task.id}>
              <Tag color="processing">待审批</Tag>
              {graph?.nodes?.find(node => node.id === task.node_id)?.name || '审批'}
              {task.approver_id && ' · ' + (user?.nickname || user?.username || '#' + task.approver_id)}
            </p>
          )
        })}
      </>}
    </section>
  )
}
