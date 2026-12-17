import { useEffect, useState } from 'react'
import { AccountNumber } from '../../../components/ReceivingAccount'
import { Alert, App, Descriptions, Spin } from 'antd'
import { ModalForm, ProFormDatePicker, ProFormText } from '@ant-design/pro-components'
import dayjs from 'dayjs'
import { getExpense, markExpensePaid } from '../../../services/oa'
import type { OaExpense, OaExpenseDetail } from '../../../types/oa'

export default function ExpensePaymentModal({ expense, close, onPaid }: {
  expense: OaExpense
  close: () => void
  onPaid: () => void
}) {
  const { message } = App.useApp()
  const [detail, setDetail] = useState<OaExpenseDetail | null>(null)
  const [isFailed, setIsFailed] = useState(false)
  useEffect(() => {
    let isActive = true
    getExpense(expense.id).then((data) => {
      if (isActive) {
        setDetail(data)
      }
    }).catch(() => {
      if (isActive) {
        setIsFailed(true)
      }
    })
    return () => { isActive = false }
  }, [expense.id])

  return <ModalForm<{ payment_date: string; voucher_no: string }>
    open title={'登记付款 · ' + expense.expense_no} width={440}
    submitter={{ submitButtonProps: { disabled: !detail } }}
    initialValues={{ payment_date: dayjs() }}
    onOpenChange={(v) => { if (!v) close() }}
    onFinish={async (values) => {
      await markExpensePaid(expense.id, {
        payment_date: dayjs(values.payment_date).format('YYYY-MM-DD'),
        voucher_no: values.voucher_no.trim(),
      })
      message.success('已登记付款')
      onPaid()
      close()
      return true
    }}>
    {isFailed && <Alert type="error" message="收款信息加载失败，请重新打开" />}
    {!detail && !isFailed && <Spin />}
    {detail && !detail.receiving_account && <Alert type="warning" style={{ marginBottom: 16 }}
      message="此单未留存收款账户，请另行核实。" />}
    {detail?.receiving_account && <Descriptions size="small" column={1} style={{ marginBottom: 16 }}>
      <Descriptions.Item label="收款人姓名">{detail.receiving_account.account_name || '-'}</Descriptions.Item>
      <Descriptions.Item label="所属银行">{detail.receiving_account.bank_name || '-'}</Descriptions.Item>
      <Descriptions.Item label="开户行">{detail.receiving_account.bank || '-'}</Descriptions.Item>
      <Descriptions.Item label="银行卡号"><AccountNumber account={detail.receiving_account} /></Descriptions.Item>
    </Descriptions>}
    <ProFormDatePicker name="payment_date" label="实际付款日期" rules={[{ required: true }]} />
    <ProFormText name="voucher_no" label="记账凭证编号" rules={[{ required: true, whitespace: true }]} fieldProps={{ maxLength: 100 }} />
  </ModalForm>
}
