import { useEffect, useState } from 'react'
import { Alert, App, Button, Descriptions, Spin } from 'antd'
import { downloadSealDocument, getSealSubmission, type SealSubmission } from '../../../services/sealWorkflow'

export default function SealApprovalDocument({ resourceId, instanceId }: { resourceId: number; instanceId: number }) {
  const { message } = App.useApp()
  const [snapshot, setSnapshot] = useState<SealSubmission | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    let active = true
    setSnapshot(null)
    setError('')
    getSealSubmission(resourceId, instanceId).then(s => { if (active) setSnapshot(s) })
      .catch(e => { if (active) setError(e.message) })
    return () => { active = false }
  }, [resourceId, instanceId])
  if (error) return <Alert type="warning" message={error} />
  if (!snapshot) return <Spin />
  return <Descriptions column={1} title="用印申请" size="small">
    <Descriptions.Item label="标题">{snapshot.title}</Descriptions.Item>
    <Descriptions.Item label="公章">{snapshot.seal_name}</Descriptions.Item>
    <Descriptions.Item label="用印事由">{snapshot.reason}</Descriptions.Item>
    <Descriptions.Item label="申请份数">{snapshot.copies}</Descriptions.Item>
    <Descriptions.Item label="送审定稿"><Button type="link" size="small"
      onClick={() => downloadSealDocument(resourceId, snapshot.version, snapshot.file_name).catch(e => message.error(e.message))}>
      V{snapshot.version} · {snapshot.file_name}
    </Button></Descriptions.Item>
  </Descriptions>
}
