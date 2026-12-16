import type { ReactNode } from 'react'

interface IPreviewToolbarProps {
  tabs?: ReactNode
  children?: ReactNode
  downloadButton: ReactNode
}

export default function PreviewToolbar({ tabs, children, downloadButton }: IPreviewToolbarProps) {
  return (
    <div className="preview-toolbar" role="group" aria-label="文档预览工具栏">
      {tabs}
      {children && <div className="preview-controls">{children}</div>}
      {downloadButton}
    </div>
  )
}
