import { copyAmount, copyText } from './detailFields'
import ApprovalProgress from './ApprovalProgress'
import type { ReactNode } from 'react'
import { Descriptions, Tag } from 'antd'
import { ApprovalDetailDrawer } from '../../components/ResizableDrawer'
import { DictTag } from '../../components/DictSelect'
import { getApprovalInstance } from '../../services/approval'
import { useUserStore } from '../../stores/users'
import { APPROVAL_STATUS_MAP, type OaBusinessTrip, type OaLoan, type OaSealApplication } from '../../types/oa'
import type { HrmLeave } from '../../types/hrm'
import PrintButton from './PrintButton'

interface IApplicationDrawerProps {
  row: OaBusinessTrip | OaLoan | OaSealApplication | HrmLeave
  onClose: () => void
  sealName?: string
  repayment?: string
}

export default function ApplicationDrawer({ row, onClose, sealName, repayment }: IApplicationDrawerProps) {
  const users = useUserStore(s => s.users)
  const nickname = (id: number) => {
    const user = users.find(item => item.id === id)
    return user?.nickname || user?.username || '#' + id
  }
  const applicant = 'employee_id' in row ? row.employee_name || `员工 #${row.employee_id}` : nickname(row.applicant_id)
  const instanceId = row.approval_instance_id
  const status = APPROVAL_STATUS_MAP[row.approval_status]
  let title: string
  let number: string
  let fields: [string, ReactNode][]
  if ('trip_no' in row) {
    title = '出差申请单'
    number = row.trip_no
    fields = [
      ['标题', row.title], ['目的地', copyText(row.destination)], ['出差目的', row.purpose],
      ['出发日期', row.start_date?.slice(0, 10)], ['返回日期', row.end_date?.slice(0, 10)],
      ['交通方式', row.transport], ['预算', copyAmount(row.budget_amount)], ['说明', row.description],
    ]
  } else if ('loan_no' in row) {
    title = '借款单'
    number = row.loan_no
    fields = [
      ['标题', row.title], ['借款类型', row.loan_type], ['借款金额', copyAmount(row.amount)],
      ['预计还款日期', row.expected_date?.slice(0, 10)], ['借款事由', copyText(row.reason)],
      ['还款状态', repayment], ['已还金额', copyAmount(row.repaid_amount)],
    ]
  } else if ('application_no' in row) {
    title = '用章申请单'
    number = row.application_no
    fields = [
      ['标题', copyText(row.title)], ['印章', sealName], ['文件名称', copyText(row.document_name)],
      ['用印份数', row.copies], ['用印日期', row.seal_date?.slice(0, 10)], ['事由', row.reason],
      ['定稿', row.workflow?.version ? `V${row.workflow.version} · ${row.workflow.file_name}` : '待上传'],
    ]
    if (row.workflow?.completed_at) {
      fields.push(['实际用印份数', row.workflow.actual_copies], ['登记人', nickname(row.workflow.completed_by)],
        ['登记时间', new Date(row.workflow.completed_at).toLocaleString('zh-CN')])
    }
  } else {
    title = '请假单'
    number = row.leave_no
    fields = [
      ['请假类型', <DictTag code="LEAVE_TYPE" value={row.leave_type} />],
      ['开始时间', row.start_date], ['结束时间', row.end_date], ['请假天数', row.duration_days], ['事由', row.reason],
    ]
  }

  return (
    <ApprovalDetailDrawer title={title + '详情'} open onClose={onClose}
      extra={<PrintButton title={title} number={number} applicant={applicant}
        status={status?.text || row.approval_status}
        loadApproval={instanceId ? () => getApprovalInstance(instanceId) : undefined} />}>
      <Descriptions bordered size="small" column={1}>
        <Descriptions.Item label="单号">{copyText(number)}</Descriptions.Item>
        <Descriptions.Item label="审批状态"><Tag color={status?.color}>{status?.text || row.approval_status}</Tag></Descriptions.Item>
        <Descriptions.Item label={'employee_id' in row ? '请假人' : '申请人'}>{applicant}</Descriptions.Item>
        {fields.map(([label, value]) => (
          <Descriptions.Item key={label} label={label}>{value === '' ? '-' : value ?? '-'}</Descriptions.Item>
        ))}
        <Descriptions.Item label="创建时间">{row.created_at}</Descriptions.Item>
      </Descriptions>
      <ApprovalProgress instanceId={instanceId} isDraft={row.approval_status === 'NONE'} />
    </ApprovalDetailDrawer>
  )
}
