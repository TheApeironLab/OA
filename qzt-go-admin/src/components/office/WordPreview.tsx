import { useEffect, useState, type ReactNode } from 'react'
import { Button, Empty, Spin } from 'antd'
import { MinusOutlined, PlusOutlined } from '@ant-design/icons'
import PreviewToolbar from './PreviewToolbar'

async function renderWord(file: Blob) {
  const { renderAsync } = await import('docx-preview')
  const container = document.implementation.createHTMLDocument().body
  await renderAsync(file, container, undefined, { useBase64URL: true, renderAltChunks: false })
  container.querySelectorAll('a').forEach(link => link.removeAttribute('href'))
  // 文档样式和内嵌图片只在沙箱内显示，不加载外部资源。
  return `<!doctype html><meta charset="utf-8">
    <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:">
    <style>body{margin:0;background:#edf0f4}.docx-wrapper{min-width:fit-content;background:transparent!important}</style>
    <body>${container.innerHTML}</body>`
}

export default function WordPreview({ file, downloadButton }: { file: Blob; downloadButton: ReactNode }) {
  const [html, setHtml] = useState<string | null>()
  const [zoom, setZoom] = useState(100)
  useEffect(() => {
    let isActive = true
    renderWord(file).then(result => {
      if (isActive) {
        setHtml(result)
      }
    }).catch(() => {
      if (isActive) {
        setHtml(null)
      }
    })
    return () => { isActive = false }
  }, [file])

  return <>
    {html === undefined && <Spin size="large" />}
    {html === null && <Empty description="无法读取 Word 文档，请下载原件查看" />}
    {html && <iframe sandbox="" title="Word 文档预览" srcDoc={html} style={{ zoom: zoom / 100 }} />}
    <PreviewToolbar downloadButton={downloadButton}>
      {html && <>
        <Button aria-label="缩小" icon={<MinusOutlined />} disabled={zoom <= 25} onClick={() => setZoom(zoom - 25)} />
        <Button type="text" title="恢复原始大小" onClick={() => setZoom(100)}>{zoom}%</Button>
        <Button aria-label="放大" icon={<PlusOutlined />} disabled={zoom >= 200} onClick={() => setZoom(zoom + 25)} />
      </>}
    </PreviewToolbar>
  </>
}
