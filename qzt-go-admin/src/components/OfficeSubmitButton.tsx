import { useState } from 'react'
import { Alert, Button, Modal, Steps } from 'antd'
import request from '../utils/request'

type OfficeForm = 'EXPENSE' | 'PAYMENT' | 'PAYMENT_RETRY' | 'SEAL'
interface OfficeStep { name: string; people: string[] }

interface Props {
  formType: OfficeForm
  onSubmit: () => Promise<void>
  size?: 'small' | 'middle' | 'large'
  type?: 'primary' | 'link' | 'default'
}

export default function OfficeSubmitButton({ formType, onSubmit, size, type = 'primary' }: Props) {
  const [open, setOpen] = useState(false)
  const [steps, setSteps] = useState<OfficeStep[]>([])
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  const preview = async () => {
    setSteps([])
    setError('')
    setOpen(true)
    setLoading(true)
    try {
      const path = await request.get<unknown, OfficeStep[]>('/approval/office/preview', { params: { form_type: formType } })
      setSteps(path)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : '无法读取审批人，请联系管理员')
    } finally { setLoading(false) }
  }
  const submit = async () => {
    setSaving(true)
    try {
      await onSubmit()
      setOpen(false)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : '提交失败，请检查单据和附件')
    } finally { setSaving(false) }
  }
  return <>
    <Button size={size} type={type} loading={loading} onClick={preview}>提交审批</Button>
    <Modal open={open} title="确认审批路径" onCancel={() => setOpen(false)}
      onOk={submit} okText="确认提交" cancelText="取消" confirmLoading={saving}
      okButtonProps={{ disabled: loading || !steps.length }}>
      {error && <Alert style={{ marginBottom: 12 }} type="error" message={error} />}
      {loading ? <span>正在查找审批人…</span> : <Steps size="small" direction="vertical" current={-1}
        items={steps.map(step => ({ title: step.name, description: step.people.join('、') }))} />}
    </Modal>
  </>
}
