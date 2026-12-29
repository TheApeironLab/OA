import request from '../utils/request'

export interface PaymentInput {
  category: string
  ordinary_non_related: boolean
  beneficiary: string
  bank: string
  account_no: string
  amount: string
  purpose: string
  basis: string
}

export interface PaymentRequest extends PaymentInput {
  id: number
  request_no: string
  applicant_id: number
  applicant_name?: string
  owner_id: number
  parent_id?: number
  kind: 'ORDINARY' | 'ACCOUNT_CHANGE' | 'BANK_RETRY'
  approval_status: string
  settlement_status: 'UNPAID' | 'PAID' | 'RETURNED'
  paid_date?: string
  paid_by?: number
  receipt_no?: string
  return_date?: string
  return_reason?: string
  return_by?: number
}

export interface PaymentDetail extends PaymentRequest {
  created_at: string
  applicant_name: string
  department_name: string
  cashier_name: string
  return_operator: string
  approval_steps: {
    instance_id: number
    node_name: string
    approver: string
    result: string
    comment: string
    handled_at: string | null
  }[]
  successor_id?: number
  submissions: {
    id: number
    instance_id?: number
    exception?: { kind: string; source_no: string; date: string; reason: string; previous_terms: PaymentInput }
    created_at: string
    terms: PaymentInput & { category_label?: string }
    evidence: { id: number; file_name: string; object_key: string }[]
  }[]
}

export interface PaymentReturn {
  kind: 'ACCOUNT_CHANGE' | 'BANK_RETRY'
  date: string
  reason: string
}

const base = '/oa/payment-requests'
export const listPayments = (params: { page: number; page_size: number; queue: string }) =>
  request.get<unknown, { list: PaymentRequest[]; total: number; cashier: boolean }>(base, { params })
export const getPayment = (id: number) => request.get<unknown, PaymentDetail>(`${base}/${id}`)
export type PaymentSubmission = PaymentDetail['submissions'][number] & { is_historical: boolean }
export const getPaymentSubmission = (id: number, instance: number) =>
  request.get<unknown, PaymentSubmission>(`${base}/${id}/submissions/${instance}`)
export const signPaymentEvidence = (id: number, instance: number, attachment: number) =>
  request.get<unknown, { url: string }>(`${base}/${id}/submissions/${instance}/evidence/${attachment}/sign`)
export const createPayment = (input: PaymentInput) => request.post<unknown, PaymentRequest>(base, input)
export const updatePayment = (id: number, input: PaymentInput) => request.put(`${base}/${id}`, input)
export const submitPayment = (row: PaymentRequest) => request.post('/approval/actions/push', {
  form_type: row.kind === 'BANK_RETRY' ? 'PAYMENT_RETRY' : 'PAYMENT', resource_id: row.id,
})
export const markPaymentPaid = (id: number, input: { date: string; receipt_no: string }) =>
  request.post(`${base}/${id}/mark-paid`, input)
export const returnPayment = (id: number, input: PaymentReturn) =>
  request.post<unknown, { id: number; request_no: string; applicant_id: number }>(`${base}/${id}/return`, input)
