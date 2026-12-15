import request from '../utils/request'

export const uploadSealDocument = (id: number, file: File) => {
  const data = new FormData()
  data.append('file', file)
  return request.post(`/oa/seal-applications/${id}/documents`, data)
}

export async function downloadSealDocument(id: number, version: number, name: string) {
  const blob = await request.get<unknown, Blob>(`/oa/seal-applications/${id}/documents/${version}`, { responseType: 'blob' })
  if (blob.type.includes('application/json')) {
    const body = JSON.parse(await blob.text())
    throw new Error(body.msg || '无法下载定稿')
  }
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export const completeSeal = (id: number, actual_copies: number, version: number, sha256: string) =>
  request.post(`/oa/seal-applications/${id}/complete`, { actual_copies, version, sha256 })

export interface SealSubmission {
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
