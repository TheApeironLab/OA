export const RESULT_TAG: Record<string, { color: string; text: string }> = {
  APPROVE: { color: 'success', text: '通过' },
  REJECT: { color: 'error', text: '已驳回' },
  AUTO_PASS: { color: 'default', text: '自动通过' },
  RETURN_BACK: { color: 'orange', text: '退回重审' },
  ADD_SIGN: { color: 'blue', text: '加签' },
  REMOVE_SIGN: { color: 'default', text: '减签' },
  TRANSFER: { color: 'gold', text: '转办' },
  DELEGATE: { color: 'purple', text: '委托' },
}
