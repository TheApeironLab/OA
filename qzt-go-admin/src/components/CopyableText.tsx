import { useEffect, useState, type ReactNode } from 'react'
import { CheckOutlined, CopyOutlined } from '@ant-design/icons'
import { App, Button, Tooltip, Typography } from 'antd'
import { copyToClipboard } from '../utils/clipboard'

interface ICopyableTextProps {
  text: string
  tooltip?: string
  children?: ReactNode
}

export default function CopyableText({ text, tooltip = '复制', children }: ICopyableTextProps) {
  const { message } = App.useApp()
  const [isCopied, setIsCopied] = useState(false)

  useEffect(() => {
    if (isCopied) {
      const timer = setTimeout(() => setIsCopied(false), 3000)
      return () => clearTimeout(timer)
    }
  }, [isCopied])

  const onCopy = async () => {
    const isSuccess = await copyToClipboard(text)
    setIsCopied(isSuccess)
    if (isSuccess) {
      message.success({ key: 'oa-copy', content: '复制成功' })
    } else {
      message.error({ key: 'oa-copy', content: '复制失败，请手动复制' })
    }
  }

  return <Typography.Text>
    {children ?? text}
    <Tooltip title={isCopied ? '已复制' : tooltip}>
      <Button type="link" size="small" aria-label={tooltip} onClick={onCopy}
        icon={isCopied ? <CheckOutlined style={{ color: 'var(--ant-color-success)' }} /> : <CopyOutlined />} />
    </Tooltip>
  </Typography.Text>
}
