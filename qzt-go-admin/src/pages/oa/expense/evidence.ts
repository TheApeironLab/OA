export function expenseEvidenceHint(category: string) {
  switch (category) {
    case 'OFFICE':
      return '请上传采购申请、发票和货物销售清单，并在明细中填写发票号码。'
    case 'COMMUNICATION':
      return '请上传通讯费发票，并在明细中填写发票号码。'
    case 'TRANSPORT':
      return '请上传市内交通车票或发票。'
    default:
      return '请上传与本次报销相关的发票或其他原始凭证。'
  }
}
