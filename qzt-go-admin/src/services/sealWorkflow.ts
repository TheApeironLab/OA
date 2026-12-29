import request from '../utils/request'

export const uploadSealDocument = (id: number, file: File) => {
  const data = new FormData()
  data.append('file', file)
  return request.post(`/oa/seal-applications/${id}/documents`, data)
}

export async function getSealDocument(id: number, version: number) {
  const blob = await request.get<unknown, Blob>(`/oa/seal-applications/${id}/documents/${version}`, { responseType: 'blob' })
  if (blob.type.includes('application/json')) {
    const body = JSON.parse(await blob.text())
    throw new Error(body.msg || '无法下载定稿')
  }
  return blob
}

export const completeSeal = (id: number, actual_copies: number, version: number, sha256: string) =>
  request.post(`/oa/seal-applications/${id}/complete`, { actual_copies, version, sha256 })

export interface SealSubmission {
  application_no: string
  title: string
  seal_name: string
  reason: string
  document_name: string
  version: number
  copies: number
  file_name: string
  sha256: string
}

export const getSealSubmission = (id: number, instanceId: number) =>
  request.get<unknown, SealSubmission>(`/oa/seal-applications/${id}/submissions/${instanceId}`, { silent: true })
