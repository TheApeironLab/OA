import { useEffect, useRef, useState } from 'react'
import { App, Form, Modal, Select, TreeSelect, Typography } from 'antd'
import { bindVasiEmployee, listEmployees } from '../../../services/hrm'
import type { HrmEmployee, HrmPosition, PendingVasiAccount } from '../../../types/hrm'
import type { DeptTreeNode } from './EmployeeEditModal'
import SupervisorSelect from './SupervisorSelect'

interface Props {
  member: PendingVasiAccount
  treeData: DeptTreeNode[]
  positions: HrmPosition[]
  onClose: () => void
  onSuccess: () => void
}
interface Fields { employee_id: number; department_id: number; position_id: number; leader_id?: number }

export default function BindVasiModal({ member, treeData, positions, onClose, onSuccess }: Props) {
  const [form] = Form.useForm<Fields>()
  const { message } = App.useApp()
  const leaderEdited = useRef(false)
  const [keyword, setKeyword] = useState('')
  const [choices, setChoices] = useState<HrmEmployee[]>([])
  const [selected, setSelected] = useState<HrmEmployee>()
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const department = Form.useWatch('department_id', form)
  useEffect(() => {
    let active = true
    const timer = setTimeout(() => {
      setLoading(true)
      listEmployees({ page: 1, page_size: 30, keyword, link_status: 'unlinked' })
        .then(data => { if (active) setChoices(data.list || []) })
        .catch(() => { if (active) setChoices([]) })
        .finally(() => { if (active) setLoading(false) })
    }, 200)
    return () => { active = false; clearTimeout(timer) }
  }, [keyword])
  const candidates = [...choices]
  if (selected && !candidates.some(row => row.id === selected.id)) candidates.push(selected)

  const save = async () => {
    const values = await form.validateFields()
    setSaving(true)
    try {
      await bindVasiEmployee(values.employee_id, {
        user_id: member.id, department_id: values.department_id, position_id: values.position_id, leader_id: leaderEdited.current ? (values.leader_id || 0) : undefined,
      })
      message.success('Vasi 成员已关联员工档案')
      onSuccess()
    } finally { setSaving(false) }
  }

  return <Modal open title="关联已有员工档案" okText="确认关联" cancelText="取消" confirmLoading={saving} onOk={save} onCancel={onClose}>
    <Typography.Paragraph>Vasi 成员：<strong>{member.nickname || member.username}</strong>（{member.username}）</Typography.Paragraph>
    <Form form={form} layout="vertical" onValuesChange={changed => { if ('leader_id' in changed) leaderEdited.current = true }}>
      <Form.Item name="employee_id" label="未关联账号的员工档案" rules={[{ required: true, message: '请选择员工档案' }]}>
        <Select showSearch filterOption={false} placeholder="搜索员工姓名或工号" loading={loading}
          options={candidates.map(row => ({ value: row.id, label: `${row.name}（${row.emp_no}）` }))}
          onSearch={setKeyword} notFoundContent={loading ? '正在查询…' : '没有匹配的未关联档案'}
          onChange={id => {
            const row = candidates.find(person => person.id === id)
            leaderEdited.current = false
            setSelected(row)
            form.setFieldsValue({ department_id: row?.department_id, position_id: row?.position_id, leader_id: member.leader_id || row?.leader_id || undefined })
          }} />
      </Form.Item>
      <Form.Item name="department_id" label="部门" rules={[{ required: true, message: '请选择部门' }]}>
        <TreeSelect disabled={!selected} treeData={treeData} treeDefaultExpandAll showSearch treeNodeFilterProp="title" onChange={() => form.setFieldValue('position_id', undefined)} />
      </Form.Item>
      <Form.Item name="position_id" label="岗位" rules={[{ required: true, message: '请选择岗位' }]}>
        <Select disabled={!selected} showSearch optionFilterProp="label"
          options={positions.filter(position => position.department_id === department).map(position => ({ label: position.name, value: position.id }))} />
      </Form.Item>
      <Form.Item name="leader_id" label="直属主管"><SupervisorSelect userId={member.id} disabled={!selected} /></Form.Item>
    </Form>
  </Modal>
}
