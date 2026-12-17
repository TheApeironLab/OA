import { AccountNumber } from '../../../components/ReceivingAccount'
import FilePreview from '../../../components/FilePreview'
import { useEffect, useState } from 'react'
import { Alert, Descriptions, List, Space, Spin, Table, Typography } from 'antd'
import { expenseEvidenceLabels } from '../../../components/OAEvidencePanel'
import type { Attachment } from '../../../types/attachment'
import type { IReceivingAccount, OaExpense, OaExpenseItem } from '../../../types/oa'
import request from '../../../utils/request'

interface Snapshot {
  receiving_account?: IReceivingAccount
  expense: OaExpense
  items: OaExpenseItem[]
  evidence: Attachment[]
}

export default function ExpenseApprovalSnapshot({ resourceId, instanceId }: { resourceId: number; instanceId: number }) {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    let active = true
    setSnapshot(null)
    setError('')
    request.get<unknown, Snapshot>('/oa/expenses/' + resourceId + '/submissions/' + instanceId)
      .then((data) => { if (active) setSnapshot(data) })
      .catch((err: Error) => { if (active) setError(err.message || '送审版本加载失败') })
    return () => { active = false }
  }, [resourceId, instanceId])

  if (error) return <Alert type="warning" message={error} />
  if (!snapshot) return <Spin />
  const { expense, items, evidence } = snapshot
  return <Space direction="vertical" style={{ width: '100%' }}>
    <Descriptions title="本次送审的报销单" column={2} bordered size="small">
      <Descriptions.Item label="报销单号">{expense.expense_no}</Descriptions.Item>
      <Descriptions.Item label="报销金额">¥{Number(expense.amount).toFixed(2)}</Descriptions.Item>
      <Descriptions.Item label="标题">{expense.title}</Descriptions.Item>
      <Descriptions.Item label="费用日期">{expense.occur_date?.slice(0, 10)}</Descriptions.Item>
      {expense.description && <Descriptions.Item label="说明" span={2}>{expense.description}</Descriptions.Item>}
      {snapshot.receiving_account && <Descriptions.Item label="收款人姓名">{snapshot.receiving_account.account_name || '-'}</Descriptions.Item>}
      {snapshot.receiving_account && <Descriptions.Item label="所属银行">{snapshot.receiving_account.bank_name || '-'}</Descriptions.Item>}
      {snapshot.receiving_account && <Descriptions.Item label="开户行">{snapshot.receiving_account.bank || '-'}</Descriptions.Item>}
      {snapshot.receiving_account && <Descriptions.Item label="银行卡号">
        <AccountNumber account={snapshot.receiving_account} />
      </Descriptions.Item>}
    </Descriptions>
    <Table size="small" pagination={false} rowKey="id" dataSource={items}
      columns={[
        { title: '费用名称', dataIndex: 'item_type' },
        { title: '金额', dataIndex: 'amount' },
        { title: '发票号码', dataIndex: 'invoice_no' },
        { title: '备注', dataIndex: 'remark' },
      ]} />
    <List size="small" dataSource={evidence} locale={{ emptyText: '无原始凭证' }} renderItem={(f) =>
      <List.Item><Space wrap>
        <FilePreview name={f.file_name} getFile={() =>
          request.get<unknown, { url: string }>(`/oa/expenses/${resourceId}/submissions/${instanceId}/evidence/${f.id}/sign`)} />
        <Typography.Text type="secondary">{expenseEvidenceLabels[f.kind ?? '']}</Typography.Text>
      </Space></List.Item>} />
  </Space>
}
