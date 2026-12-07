import { App } from 'antd'
import { ModalForm, ProFormDatePicker, ProFormText } from '@ant-design/pro-components'
import dayjs from 'dayjs'
import { markExpensePaid } from '../../../services/oa'
import type { OaExpense } from '../../../types/oa'

export default function ExpensePaymentModal({ expense, close, onPaid }: {
  expense: OaExpense
  close: () => void
  onPaid: () => void
}) {
  const { message } = App.useApp()
  return <ModalForm<{ payment_date: string; voucher_no: string }>
    open title={'登记付款 · ' + expense.expense_no} width={440}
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
    <ProFormDatePicker name="payment_date" label="实际付款日期" rules={[{ required: true }]} />
    <ProFormText name="voucher_no" label="记账凭证编号" rules={[{ required: true, whitespace: true }]} fieldProps={{ maxLength: 100 }} />
  </ModalForm>
}
