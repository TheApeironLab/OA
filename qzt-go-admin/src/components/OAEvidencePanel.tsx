import { useEffect, useState } from 'react'
import { Alert, Button, List, Popconfirm, Select, Space, Typography, Upload } from 'antd'
import { UploadOutlined } from '@ant-design/icons'
import { deleteAttachment, listAttachments, signFileURL } from '../services/attachment'
import type { Attachment } from '../types/attachment'
import request from '../utils/request'

export const expenseEvidenceLabels: Record<string, string> = {
  INVOICE: '发票',
  PURCHASE_APPROVAL: '采购申请',
  SALES_LIST: '货物销售清单',
  VOUCHER: '其他原始凭证',
}

interface Props {
  bizType: 'EXPENSE' | 'PAYMENT'
  resourceId: number
  editable?: boolean
}

export async function downloadOAEvidence(file: Attachment, snapshotPath?: string) {
  const { url } = snapshotPath
    ? await request.get<unknown, { url: string }>(snapshotPath)
    : await signFileURL(file.object_key)
  const link = document.createElement('a')
  link.href = url
  link.download = file.file_name
  link.target = '_blank'
  link.rel = 'noopener noreferrer'
  link.click()
}

export default function OAEvidencePanel({ bizType, resourceId, editable = false }: Props) {
  const [kind, setKind] = useState('INVOICE')
  const [files, setFiles] = useState<Attachment[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(false)
  const [busy, setBusy] = useState(false)
  const [revision, setRevision] = useState(0)

  useEffect(() => {
    let active = true
    setFiles([])
    setError(false)
    setLoading(true)
    listAttachments(bizType, resourceId)
      .then((rows) => { if (active) setFiles(rows ?? []) })
      .catch(() => { if (active) setError(true) })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [bizType, resourceId, revision])

  const upload = async (file: File) => {
    setBusy(true)
    try {
      const data = new FormData()
      data.append('file', file)
      data.append('kind', bizType === 'EXPENSE' ? kind : 'VOUCHER')
      await request.post('/oa/evidence/' + bizType + '/' + resourceId, data)
      setRevision((n) => n + 1)
    } finally {
      setBusy(false)
    }
  }


  return (
    <Space direction="vertical" style={{ width: '100%' }}>
      {editable && (
        <Space wrap>
          {bizType === 'EXPENSE' && <Select aria-label="凭证类别" value={kind} onChange={setKind}
            style={{ width: 160 }}
            options={Object.entries(expenseEvidenceLabels).map(([value, label]) => ({ value, label }))} />}
          <Upload showUploadList={false} disabled={busy} beforeUpload={(file) => {
            void upload(file).catch(() => undefined)
            return false
          }}>
            <Button icon={<UploadOutlined />} loading={busy}>上传凭证</Button>
          </Upload>
        </Space>
      )}
      {error ? <Alert type="error" message="凭证列表加载失败" action={<Button onClick={() => setRevision((n) => n + 1)}>重试</Button>} /> :
        <List loading={loading} dataSource={files} size="small" locale={{ emptyText: '暂无凭证' }}
          renderItem={(file) => <List.Item actions={editable ? [
            <Popconfirm key="delete" title="删除这份凭证？" onConfirm={async () => {
              await deleteAttachment(file.id)
              setRevision((n) => n + 1)
            }}><Button type="link" danger>删除</Button></Popconfirm>,
          ] : []}>
            <Space wrap>
              <Button type="link" onClick={() => { void downloadOAEvidence(file).catch(() => undefined) }}>{file.file_name}</Button>
              {bizType === 'EXPENSE' && <Typography.Text type="secondary">{expenseEvidenceLabels[file.kind ?? '']}</Typography.Text>}
            </Space>
          </List.Item>} />}
    </Space>
  )
}
