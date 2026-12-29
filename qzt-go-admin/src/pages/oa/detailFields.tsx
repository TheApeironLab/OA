import { Descriptions } from 'antd'
import CopyableText from '../../components/CopyableText'
import { AccountNumber } from '../../components/ReceivingAccount'
import type { IReceivingAccount } from '../../types/oa'

export function copyText(value?: string, isDisabled = false) {
  if (!value?.trim() || value === '-') {
    return '-'
  }
  if (isDisabled) {
    return value
  }
  return <CopyableText text={value} />
}

export function copyAmount(value: string, symbol = '¥') {
  if (!value?.trim()) {
    return '-'
  }
  const amount = Number(value.replaceAll(',', ''))
  if (!Number.isFinite(amount)) {
    return value
  }
  const text = amount.toFixed(2)
  return <CopyableText text={text} tooltip="复制金额">{symbol}{text}</CopyableText>
}

export function receivingAccountFields(account: IReceivingAccount) {
  return <>
    <Descriptions.Item label="收款人姓名">{copyText(account.account_name)}</Descriptions.Item>
    <Descriptions.Item label="所属银行">{copyText(account.bank_name)}</Descriptions.Item>
    <Descriptions.Item label="开户行">{copyText(account.bank)}</Descriptions.Item>
    <Descriptions.Item label="银行卡号"><AccountNumber account={account} /></Descriptions.Item>
  </>
}
