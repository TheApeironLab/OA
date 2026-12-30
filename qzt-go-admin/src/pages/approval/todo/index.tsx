import { useEffect, useRef, useState } from 'react'
import { Alert, App, Button, Descriptions, Form, Space, Spin, Typography } from 'antd'
import { ThunderboltOutlined } from '@ant-design/icons'
import {
  ModalForm,
  ProFormDatePicker,
  ProFormText,
  ProFormTextArea,
  ProTable,
  type ActionType,
  type ProColumns,
} from '@ant-design/pro-components'
import dayjs from 'dayjs'
import { usePerm } from '../../../components/Auth'
import AiSceneModal from '../../../components/ai/AiSceneModal'
import { useAiEnabled } from '../../../components/ai/useAiEnabled'
import { copyAmount, copyText, receivingAccountFields } from '../../oa/detailFields'
import { approveTask, listMyTodos, rejectTask } from '../../../services/approval'
import type { ApprovalTask } from '../../../types/approval'
import type { IReceivingAccount, OaExpense } from '../../../types/oa'
import request from '../../../utils/request'
import InstanceDrawer from '../InstanceDrawer'
import { submitterColumn } from '../submitterColumn'
import TransferModal from '../TransferModal'
import { pageIndexColumn } from '../../../components/IndexTag'

interface ApproveFormValues {
  comment?: string
  payment_date?: string | dayjs.Dayjs
  voucher_no?: string
}

interface CommentFormValues {
  comment?: string
}

interface ExpenseSnapshotPreview {
  receiving_account?: IReceivingAccount
  expense: OaExpense
}

export default function ApprovalTodoPage() {
  const { message } = App.useApp()
  const actionRef = useRef<ActionType>(null)
  const [approveForm] = Form.useForm<ApproveFormValues>()
  const [rejectForm] = Form.useForm<CommentFormValues>()
  const [approveOpen, setApproveOpen] = useState(false)
  const [rejectOpen, setRejectOpen] = useState(false)
  const [transferOpen, setTransferOpen] = useState(false)
  const [current, setCurrent] = useState<ApprovalTask | null>(null)
  const [expensePreview, setExpensePreview] = useState<ExpenseSnapshotPreview | null>(null)
  const [previewLoading, setPreviewLoading] = useState(false)
  const [previewError, setPreviewError] = useState('')
  const [drawerTask, setDrawerTask] = useState<ApprovalTask | null>(null)
  const hasPerm = usePerm()
  const isApproveAllowed = hasPerm('approval:todo:approve')
  const isRejectAllowed = hasPerm('approval:todo:reject')
  const isTransferAllowed = hasPerm('approval:todo:transfer')
  const [aiOpen, setAiOpen] = useState(false)
  const aiEnabled = useAiEnabled()

  useEffect(() => {
    if (!approveOpen || !current?.require_expense_payment || !current.instance) {
      setExpensePreview(null)
      setPreviewLoading(false)
      setPreviewError('')
      return
    }
    let active = true
    setExpensePreview(null)
    setPreviewError('')
    setPreviewLoading(true)
    request
      .get<unknown, ExpenseSnapshotPreview>(
        `/oa/expenses/${current.instance.resource_id}/submissions/${current.instance.id}`,
      )
      .then((data) => {
        if (active) setExpensePreview(data)
      })
      .catch((err: Error) => {
        if (active) setPreviewError(err.message || '收款信息加载失败，请核实后再操作')
      })
      .finally(() => {
        if (active) setPreviewLoading(false)
      })
    return () => {
      active = false
    }
  }, [approveOpen, current])

  const openApprove = (record: ApprovalTask) => {
    setCurrent(record)
    approveForm.resetFields()
    if (record.require_expense_payment) {
      approveForm.setFieldsValue({ payment_date: dayjs() })
    }
    setApproveOpen(true)
  }

  const openReject = (record: ApprovalTask) => {
    setCurrent(record)
    rejectForm.resetFields()
    setRejectOpen(true)
  }

  const openTransfer = (record: ApprovalTask) => {
    setCurrent(record)
    setTransferOpen(true)
  }

  const onTaskSuccess = () => {
    setDrawerTask(null)
    actionRef.current?.reload()
  }

  const renderTaskActions = (task: ApprovalTask) => {
    if (!isApproveAllowed && !isRejectAllowed && !isTransferAllowed) {
      return null
    }
    return (
      <Space className="approval-task-actions" style={{ width: '100%', justifyContent: 'flex-end' }} wrap>
        {isTransferAllowed && <Button onClick={() => openTransfer(task)}>转办</Button>}
        {isRejectAllowed && <Button danger onClick={() => openReject(task)}>驳回</Button>}
        {isApproveAllowed && (
          <Button type="primary" onClick={() => openApprove(task)}>
            {task.require_expense_payment ? '付款并通过' : '通过'}
          </Button>
        )}
      </Space>
    )
  }

  const handleApprove = async (values: ApproveFormValues) => {
    if (!current) return false
    const payment = current.require_expense_payment
      ? {
          payment_date: dayjs(values.payment_date).format('YYYY-MM-DD'),
          voucher_no: values.voucher_no?.trim(),
        }
      : undefined
    await approveTask(current.id, values.comment || undefined, payment)
    message.success(current.require_expense_payment ? '已登记付款并通过' : '已通过')
    onTaskSuccess()
    return true
  }

  const handleReject = async (values: CommentFormValues) => {
    if (!current) return false
    await rejectTask(current.id, values.comment || '')
    message.success('已驳回')
    onTaskSuccess()
    return true
  }

  const columns: ProColumns<ApprovalTask>[] = [
    pageIndexColumn(),
    {
      title: '类型',
      width: 100,
      search: false,
      render: (_, record) => record.instance?.form_type_label || record.instance?.type || '-',
    },
    {
      title: '标题',
      width: 240,
      search: false,
      ellipsis: true,
      render: (_, record) => {
        const title = record.instance?.resource_title
        return title ? (
          <Typography.Link onClick={() => setDrawerTask(record)}>{title}</Typography.Link>
        ) : (
          '-'
        )
      },
    },
    submitterColumn,
    {
      title: '当前节点',
      dataIndex: 'node_name',
      width: 120,
      search: false,
      render: (_, record) => record.node_name || '-',
    },
    { title: '轮次', dataIndex: 'node_round', width: 70, search: false },
    {
      title: '到达时间',
      dataIndex: 'created_at',
      valueType: 'dateTime',
      width: 170,
      search: false,
    },
    {
      title: '操作',
      valueType: 'option',
      width: 220,
      fixed: 'right',
      render: (_, record) => (
        <Space>
          {isApproveAllowed && (
            <Button type="link" size="small" onClick={() => openApprove(record)}>
              {record.require_expense_payment ? '付款并通过' : '通过'}
            </Button>
          )}
          {isRejectAllowed && (
            <Button type="link" size="small" danger onClick={() => openReject(record)}>
              驳回
            </Button>
          )}
          {isTransferAllowed && (
            <Button type="link" size="small" onClick={() => openTransfer(record)}>
              转办
            </Button>
          )}
          <Button type="link" size="small" onClick={() => setDrawerTask(record)}>
            详情
          </Button>
        </Space>
      ),
    },
  ]

  return (
    <>
      <ProTable<ApprovalTask>
        rowKey="id"
        actionRef={actionRef}
        columns={columns}
        scroll={{ x: 'max-content' }}
        request={async ({ current, pageSize, ...rest }) => {
          const res = await listMyTodos({ page: current, page_size: pageSize, ...rest })
          return { data: res.list, total: res.total, success: true }
        }}
        pagination={{ defaultPageSize: 10, showSizeChanger: true }}
        headerTitle="我的待办"
        toolBarRender={() =>
          aiEnabled
            ? [
                <Button key="ai" icon={<ThunderboltOutlined />} onClick={() => setAiOpen(true)}>
                  AI 摘要
                </Button>,
              ]
            : []
        }
      />
      <ModalForm<ApproveFormValues>
        title={current?.require_expense_payment ? '确认付款并通过' : '通过审批'}
        form={approveForm}
        open={approveOpen}
        onOpenChange={setApproveOpen}
        modalProps={{ destroyOnHidden: true, maskClosable: false }}
        onFinish={handleApprove}
        width={480}
      >
        {current?.require_expense_payment && (
          <>
            {previewLoading && (
              <div style={{ textAlign: 'center', padding: '12px 0' }}>
                <Spin />
              </div>
            )}
            {previewError && <Alert type="warning" message={previewError} style={{ marginBottom: 16 }} />}
            {expensePreview && (
              <Descriptions size="small" column={1} bordered style={{ marginBottom: 16 }}>
                <Descriptions.Item label="报销单号">{copyText(expensePreview.expense.expense_no)}</Descriptions.Item>
                <Descriptions.Item label="报销金额">{copyAmount(expensePreview.expense.amount)}</Descriptions.Item>
                {expensePreview.receiving_account ? receivingAccountFields(expensePreview.receiving_account) : (
                  <Descriptions.Item label="收款账户">未留存收款账户，请另行核实</Descriptions.Item>
                )}
              </Descriptions>
            )}
            <ProFormDatePicker
              name="payment_date"
              label="实际付款日期"
              rules={[{ required: true, message: '请选择实际付款日期' }]}
            />
            <ProFormText
              name="voucher_no"
              label="记账凭证编号（选填）"
              fieldProps={{ maxLength: 100 }}
            />
          </>
        )}
        <ProFormTextArea
          name="comment"
          label="备注"
          placeholder="备注(可选)"
          fieldProps={{ rows: 3 }}
        />
      </ModalForm>
      <ModalForm<CommentFormValues>
        title="驳回审批"
        form={rejectForm}
        open={rejectOpen}
        onOpenChange={setRejectOpen}
        modalProps={{ destroyOnHidden: true, maskClosable: false }}
        onFinish={handleReject}
        width={480}
      >
        <ProFormTextArea
          name="comment"
          label="驳回原因"
          placeholder="请填写驳回原因"
          rules={[{ required: true, message: '请填写驳回原因' }]}
          fieldProps={{ rows: 3 }}
        />
      </ModalForm>
      <InstanceDrawer
        instanceId={drawerTask?.instance_id ?? null}
        todoTaskId={drawerTask?.id}
        renderTaskActions={renderTaskActions}
        open={!!drawerTask}
        onClose={() => setDrawerTask(null)}
        onChanged={() => actionRef.current?.reload()}
      />
      <TransferModal
        open={transferOpen}
        task={transferOpen ? current : null}
        onClose={() => setTransferOpen(false)}
        onSuccess={() => {
          setTransferOpen(false)
          onTaskSuccess()
        }}
      />
      <AiSceneModal
        open={aiOpen}
        onClose={() => setAiOpen(false)}
        scenario="approval-summary"
        title="AI 审批摘要"
        description="汇总你当前的待审批任务,给出待办概览、建议处理优先级与积压风险提示。"
      />
    </>
  )
}
