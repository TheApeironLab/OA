import { read, utils, type WorkBook } from 'xlsx'

interface ICell {
  text: string
  rowSpan?: number
  colSpan?: number
  isNumeric: boolean
}

export interface ISheetPage {
  sheets: string[]
  index: number
  page: number
  total: number
  columns: string[]
  rows: { number: number; cells: ICell[] }[]
  isClipped: boolean
}

interface IPageRequest {
  file?: Blob
  index: number
  page: number
  pageSize: number
}

const maxColumns = 128
let book: WorkBook
let sheets: string[]

async function getPage({ file, index, page, pageSize }: IPageRequest): Promise<ISheetPage> {
  if (file) {
    book = read(await file.arrayBuffer(), { cellStyles: true, cellHTML: false })
    sheets = book.SheetNames.filter((_, i) => !book.Workbook?.Sheets?.[i]?.Hidden)
  }
  const sheet = book.Sheets[sheets[index]]
  const range = sheet['!ref'] ? utils.decode_range(sheet['!ref']) : null
  const total = range ? range.e.r + 1 : 0
  const start = (page - 1) * pageSize
  const end = Math.min(start + pageSize, total)
  const columnCount = range ? range.e.c + 1 : 0
  const columns = Array.from({ length: Math.min(maxColumns, columnCount) }, (_, i) => i)
    .filter(i => !sheet['!cols']?.[i]?.hidden)
  const rows = []
  // 只为当前页创建单元格，跨页合并区域在每页重复显示其起始值。
  const merges = (sheet['!merges'] ?? []).filter(m => m.s.r < end && m.e.r >= start)
  for (let r = start; r < end; r++) {
    if (sheet['!rows']?.[r]?.hidden) {
      continue
    }
    const cells: ICell[] = []
    for (const c of columns) {
      const cell = sheet[utils.encode_cell({ r, c })]
      cells.push({ text: cell ? utils.format_cell(cell) : '', isNumeric: cell?.t === 'n' })
    }
    rows.push({ number: r + 1, cells })
  }
  for (const { s, e } of merges) {
    const first = columns.findIndex(c => c >= s.c)
    if (first < 0 || columns[first] > e.c) {
      continue
    }
    const colSpan = columns.filter(c => c >= s.c && c <= e.c).length
    const mergedRows = rows.filter(row => row.number > s.r && row.number <= e.r + 1)
    const cell = sheet[utils.encode_cell(s)]
    mergedRows.forEach((row, i) => {
      for (let j = first; j < first + colSpan; j++) {
        row.cells[j].colSpan = 0
      }
      if (i === 0) {
        row.cells[first] = { text: cell ? utils.format_cell(cell) : '', isNumeric: cell?.t === 'n', colSpan, rowSpan: mergedRows.length }
      }
    })
  }
  return { sheets, index, page, total, columns: columns.map(utils.encode_col), rows, isClipped: columnCount > maxColumns }
}

self.onmessage = ({ data }: MessageEvent<IPageRequest>) => {
  getPage(data).then(result => self.postMessage(result)).catch(() => self.postMessage(null))
}
