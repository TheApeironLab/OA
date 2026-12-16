import { useEffect, useState } from 'react'
import { App, Button, Image, Modal, Typography } from 'antd'
import { DownloadOutlined } from '@ant-design/icons'
import WordPreview from './office/WordPreview'
import ExcelPreview from './office/ExcelPreview'
import PreviewToolbar from './office/PreviewToolbar'
import './office/preview.css'

type TPreview = { url: string; document?: Blob }

interface IFilePreviewProps {
  name: string
  label?: string
  getFile: () => Promise<Blob | { url: string }>
}

async function fetchDocument(url: string) {
  const response = await fetch(url, { referrerPolicy: 'no-referrer' })
  if (!response.ok) {
    throw new Error('无法读取附件')
  }
  return response.blob()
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
  const [preview, setPreview] = useState<TPreview>()
  const isPdf = /\.pdf$/i.test(name)
  const isWord = /\.docx$/i.test(name)
  const isExcel = /\.xlsx?$/i.test(name)
  const isDocument = isPdf || isWord || isExcel
  const isPreviewable = isDocument || /\.(png|jpe?g|gif|webp|bmp|avif)$/i.test(name)

  useEffect(() => {
    if (preview?.url.startsWith('blob:')) {
      return () => URL.revokeObjectURL(preview.url)
    }
  }, [preview])

  async function onOpen(isDownload: boolean) {
    setLoading(true)
    try {
      const file = await getFile()
      if (isDownload || (isPdf && navigator.pdfViewerEnabled === false)) {
        downloadFile(file, name)
        return
      }
      if (!isDocument) {
        setPreview({ url: file instanceof Blob ? URL.createObjectURL(file) : file.url })
        return
      }
      const blob = file instanceof Blob ? file : await fetchDocument(file.url)
      if (isPdf) {
        if (!(await blob.slice(0, 1024).text()).includes('%PDF-')) {
          throw new Error('文件不是有效的 PDF')
        }
        setPreview({ url: URL.createObjectURL(blob.slice(0, blob.size, 'application/pdf')) })
        return
      }
      const signature = new Uint8Array(await blob.slice(0, 4).arrayBuffer())
      const isZip = signature[0] === 0x50 && signature[1] === 0x4b
      const isOle = signature[0] === 0xd0 && signature[1] === 0xcf
      if (!isZip && !(isExcel && isOle)) {
        throw new Error('无法识别文档格式')
      }
      setPreview({ url: URL.createObjectURL(blob), document: blob })
    } catch {
      message.error(isDownload ? '下载失败，请重试' : '无法预览，请下载原件查看')
    } finally {
      setLoading(false)
    }
  }

  const downloadButton = preview && (
    <Button icon={<DownloadOutlined />} onClick={() => downloadFile(preview, name)}>下载原件</Button>
  )

  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', maxWidth: '100%', gap: 4 }}>
      <Button type="link" size="small" title={label} loading={isLoading} style={{ minWidth: 0, whiteSpace: 'normal', height: 'auto' }}
        onClick={() => onOpen(!isPreviewable)}>
        <span style={{ overflowWrap: 'anywhere', textAlign: 'left' }}>{label}</span>
      </Button>
      {isPreviewable && <Button type="text" size="small" icon={<DownloadOutlined />} title="下载原件"
        aria-label={`下载 ${name}`} disabled={isLoading} onClick={() => onOpen(true)} />}
      {preview && (isDocument ? (
        <Modal open title={<Typography.Text ellipsis={{ tooltip: name }} style={{ width: '100%' }}>{name}</Typography.Text>}
          width={{ xs: '96vw', sm: '80vw' }} centered onCancel={() => setPreview(undefined)}
          styles={{ header: { paddingRight: 32 }, content: { padding: 16 } }}
          footer={null}>
          <div className="office-preview">
            {preview.document && isExcel ? (
              <ExcelPreview file={preview.document} downloadButton={downloadButton} />
            ) : preview.document ? (
              <WordPreview file={preview.document} downloadButton={downloadButton} />
            ) : <>
              <iframe title={name} src={`${preview.url}#navpanes=0`} />
              <PreviewToolbar downloadButton={downloadButton} />
            </>}
          </div>
        </Modal>
      ) : (
        <Image src={preview.url} alt={name} wrapperStyle={{ display: 'none' }}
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
