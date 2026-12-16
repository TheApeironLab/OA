import { useEffect, useState } from 'react'
import { App, Button, Image, Modal, Typography } from 'antd'
import { DownloadOutlined } from '@ant-design/icons'

interface IFilePreviewProps {
  name: string
  label?: string
  getFile: () => Promise<Blob | { url: string }>
}

function downloadFile(file: Blob | { url: string }, name: string) {
  const link = document.createElement('a')
  link.download = name
  if (file instanceof Blob) {
    const url = URL.createObjectURL(file)
    link.href = url
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  } else {
    link.href = file.url
    link.target = '_blank'
    link.rel = 'noopener noreferrer'
  }
  link.click()
}

export default function FilePreview({ name, label = name, getFile }: IFilePreviewProps) {
  const { message } = App.useApp()
  const [isLoading, setLoading] = useState(false)
  const [preview, setPreview] = useState<Blob | string>()
  const [url, setUrl] = useState('')
  const isPdf = /\.pdf$/i.test(name)
  const isPreviewable = isPdf || /\.(png|jpe?g|gif|webp|bmp|avif)$/i.test(name)

  useEffect(() => {
    if (!(preview instanceof Blob)) {
      setUrl(preview ?? '')
      return
    }
    const objectUrl = URL.createObjectURL(preview)
    setUrl(objectUrl)
    return () => URL.revokeObjectURL(objectUrl)
  }, [preview])

  async function onOpen(isDownload: boolean) {
    setLoading(true)
    try {
      const file = await getFile()
      if (isDownload || (isPdf && navigator.pdfViewerEnabled === false)) {
        downloadFile(file, name)
        return
      }
      if (!isPdf) {
        setPreview(file instanceof Blob ? file : file.url)
        return
      }
      // 签名地址可能强制下载，转成本地 PDF 地址交给浏览器阅读器。
      let pdf: Blob
      if (file instanceof Blob) {
        pdf = file
      } else {
        const response = await fetch(file.url, { referrerPolicy: 'no-referrer' })
        if (!response.ok) {
          throw new Error('无法读取 PDF')
        }
        pdf = await response.blob()
      }
      if (!(await pdf.slice(0, 1024).text()).includes('%PDF-')) {
        throw new Error('文件不是有效的 PDF')
      }
      setPreview(pdf.slice(0, pdf.size, 'application/pdf'))
    } catch {
      message.error(isDownload ? '下载失败，请重试' : '无法预览，请下载原件查看')
    } finally {
      setLoading(false)
    }
  }

  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', maxWidth: '100%', gap: 4 }}>
      <Button type="link" size="small" title={label} loading={isLoading} style={{ minWidth: 0, whiteSpace: 'normal', height: 'auto' }}
        onClick={() => onOpen(!isPreviewable)}>
        <span style={{ overflowWrap: 'anywhere', textAlign: 'left' }}>{label}</span>
      </Button>
      {isPreviewable && <Button type="text" size="small" icon={<DownloadOutlined />} title="下载原件"
        aria-label={`下载 ${name}`} disabled={isLoading} onClick={() => onOpen(true)} />}
      {url && (isPdf ? (
        <Modal open title={<Typography.Text ellipsis={{ tooltip: name }} style={{ width: '100%' }}>{name}</Typography.Text>}
          width={{ xs: '96vw', sm: '80vw' }} centered onCancel={() => setPreview(undefined)}
          styles={{ header: { paddingRight: 32 }, content: { padding: 16 } }}
          footer={<Button icon={<DownloadOutlined />} onClick={() => downloadFile({ url }, name)}>下载原件</Button>}>
          <iframe title={name} src={`${url}#navpanes=0`}
            style={{ display: 'block', width: '100%', height: 'calc(96dvh - 112px)', border: 0 }} />
        </Modal>
      ) : (
        <Image src={url} alt={name} wrapperStyle={{ display: 'none' }}
          onError={() => {
            setPreview(undefined)
            message.error('无法预览，请下载原件查看')
          }}
          preview={{ visible: true, onVisibleChange: (isVisible) => {
            if (!isVisible) {
              setPreview(undefined)
            }
          } }} />
      ))}
    </span>
  )
}
