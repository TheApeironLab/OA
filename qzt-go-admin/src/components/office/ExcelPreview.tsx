import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Empty, Pagination, Spin, Tabs } from 'antd'
import PreviewToolbar from './PreviewToolbar'
import type { ISheetPage } from './excel.worker'

const pageSize = 100

export default function ExcelPreview({ file, downloadButton }: { file: Blob; downloadButton: ReactNode }) {
  const worker = useRef<Worker | null>(null)
  const [sheet, setSheet] = useState<ISheetPage | null>()

  useEffect(() => {
    const reader = new Worker(new URL('./excel.worker.ts', import.meta.url), { type: 'module' })
    worker.current = reader
    reader.onmessage = ({ data }) => setSheet(data)
    reader.onerror = () => setSheet(null)
    reader.postMessage({ file, index: 0, page: 1, pageSize })
    return () => reader.terminate()
  }, [file])

  function onPage(index: number, page: number) {
    worker.current?.postMessage({ index, page, pageSize })
  }

  return <>
    {sheet === undefined && <Spin size="large" />}
    {sheet === null && <Empty description="无法读取工作簿，请下载原件查看" />}
    {sheet && (
      <div className="office-sheet" key={`${sheet.index}-${sheet.page}`}>
        {sheet.rows.length ? <table>
          <thead><tr><th />{sheet.columns.map(col => <th key={col}>{col}</th>)}</tr></thead>
          <tbody>{sheet.rows.map(row => <tr key={row.number}>
            <th scope="row">{row.number}</th>
            {row.cells.map((cell, i) => cell.colSpan !== 0 && (
              <td key={i} rowSpan={cell.rowSpan} colSpan={cell.colSpan}
                style={{ textAlign: cell.isNumeric ? 'right' : undefined }}>{cell.text}</td>
            ))}
          </tr>)}</tbody>
        </table> : <Empty description="本页无可显示的数据" />}
      </div>
    )}
    <PreviewToolbar downloadButton={downloadButton} tabs={sheet && (
      <Tabs aria-label="工作表" size="small" activeKey={String(sheet.index)}
        items={sheet.sheets.map((label, index) => ({ key: String(index), label }))}
        onChange={key => onPage(Number(key), 1)} />
    )}>
      {sheet && <>
        {sheet.isClipped && <span>仅预览前 128 列</span>}
        <Pagination size="small" current={sheet.page} pageSize={pageSize} total={sheet.total}
          simple={sheet.total > pageSize * 5} showSizeChanger={false} hideOnSinglePage
          onChange={page => onPage(sheet.index, page)} />
      </>}
    </PreviewToolbar>
  </>
}
