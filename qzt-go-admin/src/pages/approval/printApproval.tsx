import { Fragment } from 'react'
import { flushSync } from 'react-dom'
import { createRoot } from 'react-dom/client'
import type { ApprovalInstanceDetail } from '../../types/approval'
import { RESULT_TAG } from './recordResults'
import printStyles from './printApproval.css?inline'

interface IApprovalPrint {
  detail?: ApprovalInstanceDetail
  document?: { title: string; number: string }
  business: HTMLElement
  applicant: string
  status: string
}

// 只复用详情里已加载的表格文字，保留合并单元格，不复制预览控件和文件地址。
function printRows(section: HTMLTableSectionElement) {
  return Array.from(section.rows, (row, i) => {
    if (row.classList.contains('ant-table-measure-row')) {
      return null
    }
    return (
      <tr key={i}>
        {Array.from(row.cells, (cell, j) => {
          const Cell = cell.tagName === 'TH' ? 'th' : 'td'
          return <Cell key={j} colSpan={cell.colSpan} rowSpan={cell.rowSpan}>{cell.querySelector<HTMLElement>('[data-print-account]')?.dataset.printAccount || cell.textContent || '-'}</Cell>
        })}
      </tr>
    )
  })
}

function ApprovalSheet({ detail, business, applicant, status, document: sheet }: IApprovalPrint) {
  const isPayment = detail?.type === 'PAYMENT' || detail?.type === 'PAYMENT_RETRY'
  const tables = business.querySelectorAll('table')
  const steps = sheet?.title === '请款单' ? business.querySelectorAll<HTMLElement>('.ant-timeline-item-content') : []
  const files = business.querySelectorAll<HTMLElement>('.ant-list-item button[title].ant-btn-link')
  return (
    <>
      {sheet && <>
        <h1>{sheet.title}</h1>
        {sheet.title === '报销单' && <header><span>申请人 · {applicant}</span><strong>{status}</strong></header>}
      </>}
      {!sheet && detail && <>
        <h1>{detail.form_type_label || detail.type} · 审批单</h1>
        <header><span>审批编号 #{detail.id}</span><strong>{status}</strong></header>
        <table className="info">
          <tbody>
            <tr><th>{isPayment ? '请款单号' : '标题'}</th><td colSpan={3}>{detail.resource_title || '-'}</td></tr>
            <tr><th>申请人</th><td>{applicant}</td><th>当前部门</th><td>{detail.submitter_department || '-'}</td></tr>
            <tr><th>申请时间</th><td>{detail.submit_time || '-'}</td><th>完成时间</th><td>{detail.approval_time || '-'}</td></tr>
            {detail.comment && <tr><th>备注</th><td colSpan={3}>{detail.comment}</td></tr>}
          </tbody>
        </table>
        <h2>{detail.office_snapshot ? '送审内容' : '原单内容'}</h2>
      </>}
      {Array.from(tables, (table, index) => (
        <Fragment key={index}>
          {sheet?.title === '报销单' && index > 0 && <h2>{table.tHead ? '费用明细' : '付款登记'}</h2>}
          <table>
            {table.tHead && <thead>{printRows(table.tHead)}</thead>}
            {Array.from(table.tBodies, (body, i) => <tbody key={i}>{printRows(body)}</tbody>)}
          </table>
        </Fragment>
      ))}
      {tables.length === 0 && <p>原单不存在或已删除</p>}
      {files.length > 0 && <>
        <h2>附件清单</h2>
        <ol>{Array.from(files, (file, i) => <li key={i}>{file.title}</li>)}</ol>
      </>}
      {steps.length > 0 && <>
        <h2>审批及付款进度</h2>
        <ol>{Array.from(steps, (step, i) => (
          <li key={i} style={{ whiteSpace: 'pre-wrap' }}>
            {Array.from(step.firstElementChild?.children ?? [], field => field.textContent).filter(Boolean).join(' · ')}
            {step.children[1] && <div>{step.children[1].textContent}</div>}
          </li>
        ))}</ol>
      </>}
      {detail && <>
        <h2>{sheet ? `最近可见审批记录 #${detail.id}` : '审批记录'}</h2>
        <table className="records">
          <thead><tr><th>节点</th><th>处理人</th><th>结果</th><th>时间</th><th>意见</th></tr></thead>
          <tbody>
            {detail.submit_time && <tr><td>发起申请</td><td>{detail.submitter_name || applicant}</td><td>已提交</td><td>{detail.submit_time}</td><td>-</td></tr>}
            {detail.records?.map(record => (
              <tr key={record.id}>
                <td>{record.node_name || '审批'}{record.node_round > 1 && `（第 ${record.node_round} 轮）`}</td>
                <td>{record.approver_name || '-'}</td>
                <td>{RESULT_TAG[record.result]?.text || record.result}</td>
                <td>{record.created_at}</td>
                <td>{record.comment || '-'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </>}
    </>
  )
}

export default function printApproval(props: IApprovalPrint) {
  const frame = document.createElement('iframe')
  frame.title = '打印审批单'
  frame.style.cssText = 'position:fixed;left:-10000px;width:210mm;height:297mm;border:0'
  document.body.append(frame)
  const target = frame.contentWindow!
  const root = createRoot(target.document.body)
  const cleanup = () => {
    root.unmount()
    frame.remove()
  }
  try {
    target.document.title = props.document ? `${props.document.title}-${props.document.number}` : `审批单-${props.detail?.id}`
    const style = target.document.createElement('style')
    style.textContent = printStyles
    target.document.head.append(style)
    flushSync(() => root.render(<ApprovalSheet {...props} />))
    target.addEventListener('afterprint', cleanup, { once: true })
    target.print()
  } catch (error) {
    cleanup()
    throw error
  }
}
