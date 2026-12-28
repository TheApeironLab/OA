import { useEffect, useRef, useState } from 'react'
import { App, Button, Form, Upload } from 'antd'
import { UploadOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { ModalForm, ProForm, ProFormDatePicker, ProFormDigit, ProFormSelect, ProFormText, ProFormTextArea } from '@ant-design/pro-components'
import { createSealApplication, getSealApplication, listSeals, updateSealApplication } from '../../../services/oa'
import { uploadSealDocument } from '../../../services/sealWorkflow'

interface Props {
  open: boolean
  editingId: number | null
  onOpenChange: (open: boolean) => void
  onSuccess: () => void
}

interface Values {
  title: string
  seal_id: number
  document_name: string
  copies: number
  seal_date: string | dayjs.Dayjs
  reason: string
  scope: string
}

export default function SealApplicationEditModal({ open, editingId, onOpenChange, onSuccess }: Props) {
  const { message } = App.useApp()
  const [form] = ProForm.useForm<Values>()
  const [seals, setSeals] = useState<{ label: string; value: number }[]>([])
  const [file, setFile] = useState<File | null>(null)
  const [currentFile, setCurrentFile] = useState('')
  const [loading, setLoading] = useState(false)
  const draftId = useRef<number | null>(editingId)

  useEffect(() => {
    if (!open) return
    let active = true
    draftId.current = editingId
    setFile(null)
    setCurrentFile('')
    form.resetFields()
    setLoading(true)
    Promise.all([listSeals({ page: 1, page_size: 100, type: 'OFFICIAL', status: 1 }), editingId ? getSealApplication(editingId) : null]).then(([result, a]) => {
      if (!active) return
      setSeals(result.list.map(s => ({ label: s.name, value: s.id })))
      if (a) {
        form.setFieldsValue({ title: a.title, copies: a.copies, seal_id: a.seal_id, document_name: a.document_name, seal_date: dayjs(a.seal_date), reason: a.reason, scope: a.workflow?.scope })
        setCurrentFile(a.workflow?.file_name || '')
      }
    }).catch(() => {}).finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [open, editingId, form])

  return (
    <ModalForm<Values> name="sealApplicationDraft" title={editingId ? '编辑用印申请' : '发起用印申请'} form={form} open={open}
      loading={loading} onOpenChange={onOpenChange} modalProps={{ destroyOnHidden: true, maskClosable: false }}
      width={640} grid initialValues={{ copies: 1 }}
      onFinish={async values => {
        const payload = { ...values, seal_date: dayjs(values.seal_date).format('YYYY-MM-DD') }
        if (draftId.current) await updateSealApplication(draftId.current, payload)
        else draftId.current = (await createSealApplication(payload)).id
        if (file) await uploadSealDocument(draftId.current, file)
        message.success('草稿已保存')
        onSuccess()
        return true
      }}>
      <ProFormText name="title" label="申请标题" rules={[{ required: true }]} colProps={{ span: 24 }} />
      <ProFormSelect name="scope" label="文件类别" rules={[{ required: true }]} colProps={{ span: 12 }} options={[
        { value: 'GENERAL_NON_CONTRACT', label: '普通非合同文件' },
        { value: 'CONTRACT', label: '合同文件' },
      ]} />
      <ProFormSelect name="seal_id" label="公章" rules={[{ required: true }]} options={seals} fieldProps={{ showSearch: true, optionFilterProp: 'label' }} colProps={{ span: 12 }} />
      <ProFormText name="document_name" label="文件名称" colProps={{ span: 24 }} />
      <Form.Item label="待用印定稿" extra={currentFile ? `当前定稿：${currentFile}。重新上传会保留旧版本。` : '审批前请上传定稿，单个文件最多 8 MiB。'}>
        <Upload maxCount={1} beforeUpload={f => {
          if (f.size === 0 || f.size > 8 * 1024 * 1024) { message.error('定稿不能为空或超过 8 MiB'); return Upload.LIST_IGNORE }
          setFile(f)
          return false
        }} fileList={file ? [{ uid: 'draft', name: file.name, status: 'done' }] : []} onRemove={() => setFile(null)}>
          <Button icon={<UploadOutlined />}>{currentFile ? '选择新版定稿' : '选择定稿文件'}</Button>
        </Upload>
      </Form.Item>
      <ProFormDigit name="copies" label="申请份数" min={1} fieldProps={{ precision: 0 }} rules={[{ required: true }]} colProps={{ span: 12 }} />
      <ProFormDatePicker name="seal_date" label="计划用印日期" rules={[{ required: true }]} colProps={{ span: 12 }} />
      <ProFormTextArea name="reason" label="用印事由" rules={[{ required: true }]} colProps={{ span: 24 }} />
    </ModalForm>
  )
}
