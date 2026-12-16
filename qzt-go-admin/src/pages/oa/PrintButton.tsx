import { useState, type MouseEvent } from 'react'
import { PrinterOutlined } from '@ant-design/icons'
import { App, Button } from 'antd'
import type { ApprovalInstanceDetail } from '../../types/approval'
import printApproval from '../approval/printApproval'

interface IPrintButtonProps {
  title: string
  number: string
  applicant: string
  status: string
  loadApproval?: () => Promise<ApprovalInstanceDetail | null>
}

export default function PrintButton({ title, number, applicant, status, loadApproval }: IPrintButtonProps) {
  const { message } = App.useApp()
  const [isPrinting, setIsPrinting] = useState(false)

  const onPrint = async (event: MouseEvent<HTMLElement>) => {
    const business = event.currentTarget.closest('.ant-drawer-content')?.querySelector<HTMLElement>('.ant-drawer-body')
    if (!business) {
      return
    }
    setIsPrinting(true)
    try {
      const approval = await loadApproval?.()
      if (!business.isConnected) {
        return
      }
      if (business.querySelector('.ant-spin-spinning, .ant-btn-loading, .ant-alert-error')) {
        message.warning('请等单据和凭证加载成功后再打印')
        return
      }
      printApproval({
        document: { title, number },
        detail: approval ?? undefined,
        applicant,
        status,
        business,
      })
    } catch {
      message.error(`${title}打印失败，请稍后重试`)
    } finally {
      setIsPrinting(false)
    }
  }

  return <Button icon={<PrinterOutlined />} loading={isPrinting} onClick={onPrint}>打印{title}</Button>
}
