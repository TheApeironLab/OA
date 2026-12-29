import type { DescriptionsProps } from 'antd'
import type { PaymentInput } from '../../../services/payment'
import { copyText } from '../detailFields'

export function paymentAccountItems(terms: PaymentInput, isCopyDisabled: boolean): NonNullable<DescriptionsProps['items']> {
  if (terms.category === 'SALARY' && !terms.beneficiary && !terms.bank && !terms.account_no) {
    return []
  }
  return [
    { key: 'beneficiary', label: '收款单位', children: copyText(terms.beneficiary, isCopyDisabled), span: 'filled' },
    { key: 'bank', label: '开户行', children: copyText(terms.bank, isCopyDisabled), span: 'filled' },
    { key: 'account', label: '收款账号', children: copyText(terms.account_no, isCopyDisabled), span: 'filled' },
  ]
}
