import type { ProColumns } from '@ant-design/pro-components'
import type { ApprovalTask } from '../../types/approval'

export const submitterColumn: ProColumns<ApprovalTask> = {
  title: '申请人',
  dataIndex: ['instance', 'submitter_name'],
  width: 100,
  search: false,
  ellipsis: true,
  render: (_, { instance }) => instance?.submitter_name || (instance?.submitter_id ? `#${instance.submitter_id}` : '-'),
}
