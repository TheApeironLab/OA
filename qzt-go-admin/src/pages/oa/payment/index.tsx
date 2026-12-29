import { copyAmount, copyText } from '../detailFields'
import { paymentAccountItems } from './accountItems'
import PrintButton from '../PrintButton'
import FilePreview from '../../../components/FilePreview'
import { ApprovalDetailDrawer } from '../../../components/ResizableDrawer'
import dayjs from 'dayjs'
import PaymentProgress from './PaymentProgress'
import { useEffect, useRef, useState } from 'react'
import { Alert, App, Button, Checkbox, Collapse, Descriptions, Form, Input, InputNumber, Modal, Segmented, Select, Space, Tag, Typography } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { ProTable, type ActionType, type ProColumns } from '@ant-design/pro-components'
import { useSearchParams } from 'react-router-dom'
import OAEvidencePanel from '../../../components/OAEvidencePanel'
import OfficeSubmitButton from '../../../components/OfficeSubmitButton'
import ApprovalFlowSetup from '../../../components/ApprovalFlowSetup'
import { createPayment, getPayment, listPayments, markPaymentPaid, returnPayment, signPaymentEvidence, submitPayment, updatePayment, type PaymentDetail, type PaymentInput, type PaymentRequest, type PaymentReturn } from '../../../services/payment'
import { useDictStore } from '../../../stores/dict'
import { useAuthStore } from '../../../stores/auth'
import { APPROVAL_STATUS_MAP, canResubmitApproval } from '../../../types/oa'

const kinds = { ORDINARY: '普通请款', BANK_RETRY: '网银退回重办', ACCOUNT_CHANGE: '收款账户变更' }
const settlements = { UNPAID: '待付款', PAID: '已付款', RETURNED: '已退回' }

function approvalTag(status: string) {
  const label = APPROVAL_STATUS_MAP[status]
  return <Tag color={label?.color}>{label?.text || status}</Tag>
}

function settlementText(row: PaymentRequest) {
  return row.approval_status === 'APPROVED' ? settlements[row.settlement_status] : '待审批完成'
}

function PaymentFields({ accountsOnly }: { accountsOnly: boolean }) {
  const dictionary = useDictStore(s => s.dicts.find(d => d.code === 'OA_PAYMENT_CATEGORY'))
  const category = Form.useWatch('category')
  const isSalary = category === 'SALARY'
  const options = dictionary?.status === 1 ? useDictStore.getState().options(dictionary.code) : []
  if (category === 'SERVICE') {
    options.push({ value: 'SERVICE', label: '购买服务' })
  }
  return <>
    <Form.Item label="请款类别" name="category" rules={[{ required: true, message: '请选择请款类别' }]}>
      <Select showSearch optionFilterProp="label" disabled={accountsOnly} options={options} placeholder="请选择请款类别" />
    </Form.Item>
    <Form.Item
      label="请款金额（元）"
      name="amount"
      rules={[
        { required: true, message: '请输入请款金额' },
        {
          validator: (_, v) => {
            if (v === undefined || v === null || v === '') return Promise.resolve()
            const num = Number(v)
            if (!(num > 0)) return Promise.reject(new Error('请款金额须大于 0'))
            if (num > 5000000) return Promise.reject(new Error('单笔请款金额不能超过 500 万元'))
            return Promise.resolve()
          },
        },
      ]}
    >
      <InputNumber stringMode min="0" precision={2} disabled={accountsOnly} style={{ width: '100%' }} />
    </Form.Item>
    {!isSalary && <>
      <Form.Item label="收款单位" name="beneficiary" rules={[{ required: true, whitespace: true, message: '请输入收款单位' }]}><Input maxLength={150} /></Form.Item>
      <Form.Item label="开户行" name="bank" rules={[{ required: true, whitespace: true, message: '请输入开户行' }]}><Input maxLength={150} /></Form.Item>
      <Form.Item
        label="收款账号"
        name="account_no"
        rules={[
          { required: true, whitespace: true, message: '请输入收款账号' },
          {
            validator: (_, v) => {
              const cleaned = typeof v === 'string' ? v.replace(/\s+/g, '') : ''
              if (!cleaned) return Promise.resolve()
              return /^[0-9A-Za-z-]{4,64}$/.test(cleaned)
                ? Promise.resolve()
                : Promise.reject(new Error('收款账号仅支持 4-64 位字母、数字或短横线'))
            },
          },
        ]}
      >
        <Input maxLength={64} autoComplete="off" />
      </Form.Item>
    </>}
    <Form.Item label="用途" name="purpose" rules={[{ required: true, whitespace: true, message: '请输入用途' }]}><Input.TextArea maxLength={500} disabled={accountsOnly} /></Form.Item>
    <Form.Item label="付款依据" name="basis" rules={[{ required: true, whitespace: true, message: '请输入付款依据' }]}>
      <Input.TextArea placeholder={isSalary ? '如：2026年12月工资表（保存后请上传工资明细表附件）' : '合同编号、订单或其他付款依据'} maxLength={500} disabled={accountsOnly} />
    </Form.Item>
    {!isSalary && (
      <Form.Item
        name="ordinary_non_related"
        valuePropName="checked"
        rules={[
          {
            validator: (_, v) => (v ? Promise.resolve() : Promise.reject(new Error('请确认此单符合试点范围'))),
          },
        ]}
      >
        <Checkbox disabled={accountsOnly}>此单符合试点范围（普通非关联采购或服务，单笔不超过 500 万元）</Checkbox>
      </Form.Item>
    )}
  </>
}

export default function PaymentPage() {
  const { message } = App.useApp()
  const table = useRef<ActionType>(null)
  const [params, setParams] = useSearchParams()
  const selected = Number(params.get('id'))
  const [row, setRow] = useState<PaymentDetail | null>(null)
  const [loadError, setLoadError] = useState(false)
  const [refresh, setRefresh] = useState(0)
  const [queue, setQueue] = useState('all')
  const [cashier, setCashier] = useState(false)
  const [edit, setEdit] = useState<'new' | 'edit' | null>(null)
  const [action, setAction] = useState<'pay' | 'return' | null>(null)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm<PaymentInput>()
  const [cashierForm] = Form.useForm<{ date: string; receipt_no: string; reason: string; kind: PaymentReturn['kind'] }>()
  const categoryLabel = useDictStore(s => s.label('OA_PAYMENT_CATEGORY', row?.category))
  const userID = useAuthStore(s => s.profile?.id)

  useEffect(() => {
    let active = true
    setRow(null)
    setLoadError(false)
    if (selected > 0) getPayment(selected).then(data => { if (active) setRow(data) }).catch(() => { if (active) setLoadError(true) })
    return () => { active = false }
  }, [selected, refresh])

  const show = (id?: number) => {
    const next = new URLSearchParams(params)
    if (id) next.set('id', String(id))
    else next.delete('id')
    setParams(next)
  }
  const reload = () => { table.current?.reload(); setRefresh(value => value + 1) }
  const editDraft = (mode: 'new' | 'edit') => {
    form.resetFields()
    form.setFieldsValue(mode === 'edit' && row ? row : { category: useDictStore.getState().options('OA_PAYMENT_CATEGORY')[0]?.value, ordinary_non_related: false })
    setEdit(mode)
  }
  const saveDraft = async () => {
    const raw = await form.validateFields()
    const input: PaymentInput = raw.category === 'SALARY'
      ? { ...raw, beneficiary: '', bank: '', account_no: '', ordinary_non_related: false }
      : raw
    setBusy(true)
    try {
      if (edit === 'new') {
        const created = await createPayment(input)
        show(created.id)
      } else if (row) {
        await updatePayment(row.id, input)
      }
      setEdit(null)
      message.success('草稿已保存')
      reload()
    } finally { setBusy(false) }
  }
  const submit = async () => {
    if (!row) return
    setBusy(true)
    try { await submitPayment(row); message.success('已提交审批'); reload() } finally { setBusy(false) }
  }
  const openAction = (kind: 'pay' | 'return') => {
    cashierForm.resetFields()
    const now = new Date()
    cashierForm.setFieldsValue({ date: new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0,10), kind: 'BANK_RETRY' })
    setAction(kind)
  }
  const saveAction = async () => {
    if (!row) return
    const input = await cashierForm.validateFields()
    setBusy(true)
    try {
      if (action === 'pay') {
        await markPaymentPaid(row.id, { date: input.date, receipt_no: input.receipt_no })
        message.success('已登记付款')
      } else {
        const child = await returnPayment(row.id, { date: input.date, reason: input.reason, kind: input.kind })
        message.success('退回已登记，已生成关联单据 ' + child.request_no)
        if (child.applicant_id === userID) show(child.id)
      }
      setAction(null)
      reload()
    } finally { setBusy(false) }
  }

  const editable = !!row && row.applicant_id === userID && canResubmitApproval(row.approval_status) && row.settlement_status === 'UNPAID'
  // 账户变更草稿会沿用退回单的原收款资料，重新送审后再开放复制。
  const isAccountCopyDisabled = row?.settlement_status === 'RETURNED' ||
    (row?.kind === 'ACCOUNT_CHANGE' && canResubmitApproval(row.approval_status))
  const columns: ProColumns<PaymentRequest>[] = [
    { title: '请款单', dataIndex: 'request_no', render: (_, value) => <Button type="link" onClick={() => show(value.id)}>{value.request_no}</Button> },
    { title: '申请人', dataIndex: 'applicant_name', width: 100, ellipsis: true, render: (_, row) => row.applicant_name || `#${row.applicant_id}` },
    { title: '类型', render: (_, value) => kinds[value.kind] },
    { title: '收款单位', dataIndex: 'beneficiary', render: (_, value) => value.category === 'SALARY' && !value.beneficiary ? '工资总额代发' : (value.beneficiary || '-') },
    { title: '金额（元）', dataIndex: 'amount', align: 'right' },
    { title: '审批', render: (_, value) => approvalTag(value.approval_status) },
    { title: '付款', render: (_, value) => settlementText(value) },
  ]

  return <>
    <ProTable<PaymentRequest> rowKey="id" actionRef={table} search={false} columns={columns} scroll={{ x: 'max-content' }}
      headerTitle="请款申请" params={{ queue }}
      request={async ({ current = 1, pageSize = 10 }) => {
        const data = await listPayments({ page: current, page_size: pageSize, queue })
        setCashier(data.cashier)
        return { data: data.list, total: data.total, success: true }
      }}
      toolbar={{ filter: <Segmented value={queue} onChange={setQueue} options={[
        { label: '可查看', value: 'all' }, { label: '我的请款', value: 'mine' }, ...(cashier ? [{ label: '待付款', value: 'cashier' }] : []),
      ]} /> }}
      toolBarRender={() => [
        <ApprovalFlowSetup key="flow" formType="PAYMENT" label="请款审批" />,
        <ApprovalFlowSetup key="retry" formType="PAYMENT_RETRY" label="退回重办审批" />,
        <Button key="create" type="primary" icon={<PlusOutlined />} onClick={() => editDraft('new')}>新建请款</Button>,
      ]} />
    <ApprovalDetailDrawer title={row ? kinds[row.kind] : '请款详情'} open={selected > 0} onClose={() => show()} loading={!row && !loadError}
      extra={row && row.id === selected && (
        <PrintButton title="请款单" number={row.request_no}
          applicant={row.applicant_name || '#' + row.applicant_id}
          status={APPROVAL_STATUS_MAP[row.approval_status]?.text || row.approval_status} />
      )}>
      {loadError && <Alert type="error" message="无法读取请款单，请检查访问权限或重试" />}
      {row && <Space direction="vertical" size="large" style={{ width: '100%' }}>
        <Descriptions bordered size="small" column={2} items={[
          { key: 'no', label: '单号', children: copyText(row.request_no), span: 2 },
          { key: 'applicant', label: '申请人', children: row.applicant_name || '#' + row.applicant_id },
          { key: 'department', label: '申请部门', children: row.department_name || '未设置' },
          { key: 'time', label: row.submissions.length ? '申请时间' : '创建时间', children: dayjs(row.submissions.at(-1)?.created_at ?? row.created_at).format('YYYY-MM-DD HH:mm:ss'), span: 2 },
          { key: 'status', label: '审批', children: approvalTag(row.approval_status) },
          { key: 'paid', label: '付款', children: settlementText(row) },
          { key: 'cat', label: '请款类别', children: row.category === 'SERVICE' ? '购买服务' : categoryLabel },
          { key: 'amount', label: '金额', children: copyAmount(row.amount) },
          ...paymentAccountItems(row, isAccountCopyDisabled),
          { key: 'purpose', label: '用途', children: copyText(row.purpose), span: 2 },
          { key: 'basis', label: '付款依据', children: copyText(row.basis), span: 2 },
        ]} />
        {(row.parent_id || row.successor_id) ? <Space>{row.parent_id && <Button onClick={() => show(row.parent_id)}>查看原请款单</Button>}{!!row.successor_id && <Button onClick={() => show(row.successor_id)}>查看退回重办单</Button>}</Space> : null}
        <section><Typography.Title level={5}>付款依据附件</Typography.Title>
          <OAEvidencePanel bizType="PAYMENT" resourceId={row.id} editable={editable} />
        </section>
        <PaymentProgress row={row} />
        {!!row.submissions.length && <Collapse key={row.id} items={row.submissions.map(s => ({
          key: s.id,
          label: '送审快照 · ' + dayjs(s.created_at).format('YYYY-MM-DD HH:mm:ss'),
          children: <Space direction="vertical">
            <span>{[s.terms.beneficiary || (s.terms.category === 'SALARY' ? '工资总额代发' : ''), '¥' + s.terms.amount].filter(Boolean).join(' · ')}</span>
            {(s.terms.bank || s.terms.account_no) && <span>{[s.terms.bank, s.terms.account_no].filter(Boolean).join(' · ')}</span>}
            <span>{s.terms.purpose} · {s.terms.basis}</span>
            {s.evidence.map(file => s.instance_id ? (
              <FilePreview key={file.id} name={file.file_name} getFile={() => signPaymentEvidence(row.id, s.instance_id!, file.id)} />
            ) : <span key={file.id}>{file.file_name}</span>)}</Space>,
        }))} />}
        <Space wrap>
          {editable && row.kind !== 'BANK_RETRY' && <Button onClick={() => editDraft('edit')}>编辑草稿</Button>}
          {editable && <OfficeSubmitButton formType={row.kind === 'BANK_RETRY' ? 'PAYMENT_RETRY' : 'PAYMENT'} onSubmit={submit} />}
          {cashier && row.approval_status === 'APPROVED' && row.settlement_status === 'UNPAID' && <Button type="primary" onClick={() => openAction('pay')}>登记已付款</Button>}
          {cashier && row.approval_status === 'APPROVED' && row.settlement_status !== 'RETURNED' && <Button onClick={() => openAction('return')}>登记退回或账户错误</Button>}
        </Space>
      </Space>}
    </ApprovalDetailDrawer>
    <Modal open={!!edit} title={edit === 'new' ? '新建请款草稿' : '编辑请款草稿'} okText="保存草稿" onCancel={() => setEdit(null)} onOk={saveDraft} confirmLoading={busy} forceRender>
      <Form form={form} layout="vertical"><PaymentFields accountsOnly={edit === 'edit' && row?.kind === 'ACCOUNT_CHANGE'} /></Form>
    </Modal>
    <Modal open={!!action} zIndex={1100} title={action === 'pay' ? '登记已付款' : '登记退回或账户错误'} okText="确认登记" onCancel={() => setAction(null)} onOk={saveAction} confirmLoading={busy} forceRender>
      {action === 'pay' && row && <Descriptions size="small" column={1} style={{ marginBottom: 16 }} items={[
        { key: 'no', label: '请款单号', children: copyText(row.request_no) },
        { key: 'amount', label: '金额', children: copyAmount(row.amount) },
        ...paymentAccountItems(row, isAccountCopyDisabled),
      ]} />}
      <Form form={cashierForm} layout="vertical">
        <Form.Item label={action === 'pay' ? '实际付款日期' : '退回或发现日期'} name="date" rules={[{ required: true }]}><Input type="date" /></Form.Item>
        {action === 'pay' ? <Form.Item label="银行回单编号" name="receipt_no" rules={[{ required: true }]}><Input maxLength={100} /></Form.Item> : <>
          <Form.Item label="退回原因类型" name="kind"><Select options={[
            { value: 'BANK_RETRY', label: '网银制单错误，由出纳重办' },
            ...(row?.category === 'SALARY' ? [] : [{ value: 'ACCOUNT_CHANGE', label: '收款信息错误，由经办人更正' }]),
          ]} /></Form.Item>
          <Form.Item label="原因说明" name="reason" rules={[{ required: true }]}><Input.TextArea maxLength={500} /></Form.Item>
          <Alert type="info" message="原单将停止付款，新单须补充依据并重新审批。" />
        </>}
      </Form>
    </Modal>
  </>
}
