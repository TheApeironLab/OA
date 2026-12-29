import { copyAmount, copyText } from '../detailFields'
import { paymentAccountItems } from './accountItems'
import FilePreview from '../../../components/FilePreview'
import { useEffect, useState } from 'react'
import { Alert, Descriptions, List, Spin } from 'antd'
import { useDictStore } from '../../../stores/dict'
import { getPaymentSubmission, signPaymentEvidence, type PaymentSubmission } from '../../../services/payment'

export default function PaymentApprovalSnapshot({ resourceId, instanceId }: { resourceId: number; instanceId: number }) {
  const [record, setRecord] = useState<PaymentSubmission | null>(null)
  const categoryLabel = useDictStore(s => s.label('OA_PAYMENT_CATEGORY', record?.terms.category))
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    let active = true
    setRecord(null)
    setFailed(false)
    getPaymentSubmission(resourceId, instanceId)
      .then(data => { if (active) setRecord(data) })
      .catch(() => { if (active) setFailed(true) })
    return () => { active = false }
  }, [resourceId, instanceId])
  if (failed) return <Alert type="error" message="无法读取本次送审的请款资料" />
  if (!record) return <Spin />
  const { terms, evidence } = record
  return <>
    <Descriptions title="本次送审的付款资料" size="small" column={1} bordered items={[
      ...(record.exception ? [
        { key: 'source', label: '原请款单', children: copyText(record.exception.source_no) },
        { key: 'reason', label: '退回原因', children: record.exception.date + ' · ' + record.exception.reason },
        ...([record.exception.previous_terms.beneficiary, record.exception.previous_terms.bank, record.exception.previous_terms.account_no].some(Boolean) ? [
          { key: 'original', label: '原批准收款资料', children: [record.exception.previous_terms.beneficiary, record.exception.previous_terms.bank, record.exception.previous_terms.account_no].filter(Boolean).join(' · ') },
        ] : []),
      ] : []),
      { key: 'category', label: '请款类别', children: terms.category_label ?? (terms.category === 'SERVICE' ? '购买服务' : categoryLabel) },
      ...paymentAccountItems(terms, record.is_historical !== false),
      { key: 'amount', label: '金额（元）', children: copyAmount(terms.amount, '') },
      { key: 'purpose', label: '用途', children: copyText(terms.purpose) },
      { key: 'basis', label: '付款依据', children: copyText(terms.basis) },
    ]} />
    <List size="small" dataSource={evidence} renderItem={file => <List.Item>
      <FilePreview name={file.file_name} getFile={() => signPaymentEvidence(resourceId, instanceId, file.id)} />
    </List.Item>} />
  </>
}
