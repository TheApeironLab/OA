import ApplicationDrawer from '../ApplicationDrawer'
import FilePreview from '../../../components/FilePreview'
import { useEffect, useRef, useState } from 'react'
import { App, Button, InputNumber, Modal, Popconfirm, Select, Space, Tabs, Tag } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { ProTable, type ActionType, type ProColumns } from '@ant-design/pro-components'
import { useAuthStore } from '../../../stores/auth'
import { completeSeal, getSealDocument } from '../../../services/sealWorkflow'
import OfficeSubmitButton from '../../../components/OfficeSubmitButton'
import Auth from '../../../components/Auth'
import ApprovalFlowSetup from '../../../components/ApprovalFlowSetup'
import {
  deleteSeal,
  deleteSealApplication,
  listSealApplications,
  listSeals,
  submitSealApplicationApproval,
} from '../../../services/oa'
import { listUserOptions } from '../../../services/system'
import {
  APPROVAL_STATUS_MAP,
  APPROVAL_STATUS_OPTIONS,
  canResubmitApproval,
  SEAL_STATUS_MAP,
  SEAL_STATUS_OPTIONS,
  SEAL_TYPE_MAP,
  SEAL_TYPE_OPTIONS,
  type OaSeal,
  type OaSealApplication,
} from '../../../types/oa'
import SealEditModal from './SealEditModal'
import SealApplicationEditModal from './ApplicationEditModal'
import { pageIndexColumn } from '../../../components/IndexTag'

/** 循环分页拉全量印章,供印章名映射与下拉选择用 */
const loadAllSeals = async (): Promise<OaSeal[]> => {
  const pageSize = 100
  const all: OaSeal[] = []
  let page = 1
  for (;;) {
    const res = await listSeals({ page, page_size: pageSize })
    all.push(...res.list)
    if (all.length >= res.total || res.list.length === 0) break
    page++
  }
  return all
}

export default function SealPage() {
  const [detail, setDetail] = useState<OaSealApplication | null>(null)
  const userID = useAuthStore(s => s.profile?.id)
  const canManageRegistry = useAuthStore(s => s.permissions.includes('*') || !!s.profile?.roles?.some(r => r.status === 1 && ['oa_seal_admin', 'super_admin'].includes(r.code)))
  const [completing, setCompleting] = useState<OaSealApplication | null>(null)
  const [copies, setCopies] = useState<number | null>(null)
  const [saving, setSaving] = useState(false)
  const { message } = App.useApp()
  const sealActionRef = useRef<ActionType>(null)
  const appActionRef = useRef<ActionType>(null)
  const [sealMap, setSealMap] = useState<Map<number, OaSeal>>(new Map())
  const [userMap, setUserMap] = useState<Map<number, string>>(new Map())
  const [sealOpen, setSealOpen] = useState(false)
  const [editingSealId, setEditingSealId] = useState<number | null>(null)
  const [appOpen, setAppOpen] = useState(false)
  const [editingAppId, setEditingAppId] = useState<number | null>(null)

  /** 加载印章台账与用户简表,构建 id→印章名 / id→昵称 映射 */
  const loadMaps = async () => {
    const [seals, users] = await Promise.all([loadAllSeals(), listUserOptions().catch(() => ({ list: [] }))])
    const sMap = new Map<number, OaSeal>()
    seals.forEach((s) => sMap.set(s.id, s))
    setSealMap(sMap)
    const uMap = new Map<number, string>()
    users.list.forEach((u) => uMap.set(u.id, u.nickname || u.username))
    setUserMap(uMap)
  }

  useEffect(() => {
    loadMaps().catch(() => {
      // 拦截器已提示
    })
  }, [])

  const handleDeleteSeal = async (id: number) => {
    await deleteSeal(id)
    message.success('已删除')
    await loadMaps()
    sealActionRef.current?.reload()
  }

  const handleSubmitApp = async (record: OaSealApplication) => {
    await submitSealApplicationApproval(record.id)
    message.success('已提交审批')
    appActionRef.current?.reload()
  }

  const handleDeleteApp = async (id: number) => {
    await deleteSealApplication(id)
    message.success('已删除')
    appActionRef.current?.reload()
  }

  // ---------- Tab1 印章台账 ----------
  const sealColumns: ProColumns<OaSeal>[] = [
    pageIndexColumn({ width: 60 }),
    { title: '印章名称', dataIndex: 'name', width: 160 },
    {
      title: '类型',
      dataIndex: 'type',
      width: 100,
      valueType: 'select',
      renderFormItem: () => <Select options={[...SEAL_TYPE_OPTIONS]} placeholder="全部" allowClear />,
      render: (_, r) => {
        const s = SEAL_TYPE_MAP[r.type] ?? { text: r.type, color: 'default' }
        return <Tag color={s.color}>{s.text}</Tag>
      },
    },
    {
      title: '保管人',
      dataIndex: 'keeper_id',
      width: 100,
      search: false,
      render: (_, r) => (r.keeper_id ? userMap.get(r.keeper_id) ?? `#${r.keeper_id}` : '-'),
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 90,
      valueType: 'select',
      renderFormItem: () => <Select options={[...SEAL_STATUS_OPTIONS]} placeholder="全部" allowClear />,
      render: (_, r) => {
        const s = SEAL_STATUS_MAP[r.status]
        return s ? <Tag color={s.color}>{s.text}</Tag> : '-'
      },
    },
    { title: '备注', dataIndex: 'remark', width: 180, search: false, ellipsis: true },
    {
      title: '操作',
      valueType: 'option',
      width: 120,
      fixed: 'right',
      render: (_, record) => (
        <Space>
          {canManageRegistry && <Button type="link" size="small" onClick={() => { setEditingSealId(record.id); setSealOpen(true) }}>编辑</Button>}
          {canManageRegistry && <Popconfirm title="确认删除?" okText="删除" okButtonProps={{ danger: true }} cancelText="取消" onConfirm={() => handleDeleteSeal(record.id)}>
              <Button type="link" size="small" danger>删除</Button>
            </Popconfirm>}
        </Space>
      ),
    },
  ]

  // ---------- Tab2 用印申请 ----------
  const appColumns: ProColumns<OaSealApplication>[] = [
    pageIndexColumn({ width: 60 }),
    { title: '单号', dataIndex: 'application_no', width: 150,
      render: (_, row) => <Button type="link" style={{ padding: 0 }} onClick={() => setDetail(row)}>{row.application_no}</Button>,
    },
    { title: '标题', dataIndex: 'title', width: 160, ellipsis: true },
    {
      title: '印章',
      dataIndex: 'seal_id',
      width: 130,
      search: false,
      render: (_, r) => sealMap.get(r.seal_id)?.name ?? `#${r.seal_id}`,
    },
    { title: '用印待办', key: 'pending_keeper', dataIndex: 'pending_keeper', hideInTable: true, renderFormItem: () => <Select allowClear placeholder="全部" options={[{ value: 'true', label: '待我用印' }]} /> },
    { title: '文件名称', dataIndex: 'document_name', width: 160, search: false, ellipsis: true },
    { title: '份数', dataIndex: 'copies', width: 70, search: false },
    { title: '用印日期', dataIndex: 'seal_date', width: 110, search: false, render: (_, r) => r.seal_date?.slice(0, 10) },
    { title: '定稿', key: 'document', width: 180, search: false, render: (_, r) => {
      const w = r.workflow
      return w?.version ? <FilePreview name={w.file_name} label={`V${w.version} · ${w.file_name}`}
        getFile={() => getSealDocument(r.id, w.version)} /> : '待上传'
    } },
    { title: '用印登记', key: 'seal_result', width: 200, search: false, render: (_, r) => {
      const w = r.workflow
      if (w?.completed_at) return <Space direction="vertical" size={0}><Tag color="green">已用印 · {w.actual_copies} 份</Tag><small>{userMap.get(w.completed_by) || `#${w.completed_by}`} · {new Date(w.completed_at).toLocaleString('zh-CN')}</small></Space>
      if (r.approval_status === 'APPROVED') return w?.version ? <Tag color="blue">待用印</Tag> : '历史申请'
      return '—'
    } },
    { title: '事由', dataIndex: 'reason', width: 160, search: false, ellipsis: true },
    {
      title: '审批状态',
      dataIndex: 'approval_status',
      width: 100,
      valueType: 'select',
      renderFormItem: () => <Select options={[...APPROVAL_STATUS_OPTIONS]} placeholder="全部" allowClear />,
      render: (_, r) => {
        const s = APPROVAL_STATUS_MAP[r.approval_status] ?? APPROVAL_STATUS_MAP.NONE
        return <Tag color={s.color}>{s.text}</Tag>
      },
    },
    {
      title: '操作',
      valueType: 'option',
      width: 160,
      fixed: 'right',
      render: (_, record) => (
        <Space>
          {record.approval_status === 'APPROVED' && !!record.workflow?.version && !record.workflow.completed_at && sealMap.get(record.seal_id)?.keeper_id === userID && (
            <Button type="link" size="small" onClick={() => { setCompleting(record); setCopies(record.copies) }}>登记用印</Button>
          )}
          {record.applicant_id === userID && canResubmitApproval(record.approval_status) && (
            <OfficeSubmitButton formType="SEAL" size="small" type="link" onSubmit={() => handleSubmitApp(record)} />
          )}
          {record.applicant_id === userID && canResubmitApproval(record.approval_status) && (
            <Auth perm="oa:seal:edit">
              <Button type="link" size="small" onClick={() => { setEditingAppId(record.id); setAppOpen(true) }}>编辑</Button>
            </Auth>
          )}
          {record.applicant_id === userID && record.approval_status === 'NONE' && (
            <Auth perm="oa:seal:delete">
              <Popconfirm title="确认删除?" okText="删除" okButtonProps={{ danger: true }} cancelText="取消" onConfirm={() => handleDeleteApp(record.id)}>
                <Button type="link" size="small" danger>删除</Button>
              </Popconfirm>
            </Auth>
          )}
        </Space>
      ),
    },
  ]

  return (
    <>
      <Tabs
        defaultActiveKey="applications"
        items={[
          {
            key: 'seals',
            label: '印章台账',
            children: (
              <ProTable<OaSeal>
                rowKey="id"
                actionRef={sealActionRef}
                columns={sealColumns}
                scroll={{ x: 'max-content' }}
                request={async (params) => {
                  const { current, pageSize, ...rest } = params
                  const data = await listSeals({ page: current || 1, page_size: pageSize || 10, ...rest })
                  return { data: data.list, total: data.total, success: true }
                }}
                toolBarRender={() => [
                  canManageRegistry && <Button key="add" type="primary" icon={<PlusOutlined />} onClick={() => { setEditingSealId(null); setSealOpen(true) }}>新增印章</Button>,
                ]}
                headerTitle="印章台账"
              />
            ),
          },
          {
            key: 'applications',
            label: '用印申请',
            children: (
              <ProTable<OaSealApplication>
                rowKey="id"
                actionRef={appActionRef}
                columns={appColumns}
                scroll={{ x: 'max-content' }}
                request={async (params) => {
                  const { current, pageSize, ...rest } = params
                  const data = await listSealApplications({ page: current || 1, page_size: pageSize || 10, ...rest })
                  return { data: data.list, total: data.total, success: true }
                }}
                toolBarRender={() => [
                  <Auth perm="oa:seal:add" key="add">
                    <Button type="primary" icon={<PlusOutlined />} onClick={() => { setEditingAppId(null); setAppOpen(true) }}>发起用印申请</Button>
                  </Auth>,
                ]}
                headerTitle={
                  <Space align="center">
                    <span>用印申请</span>
                    <ApprovalFlowSetup formType="SEAL" label="用印审批" />
                  </Space>
                }
              />
            ),
          },
        ]}
      />
      <Modal title="登记实际用印" open={!!completing} onCancel={() => setCompleting(null)}
        okText="确认已用印" confirmLoading={saving} okButtonProps={{ disabled: !copies || copies > (completing?.copies ?? 0) }}
        onOk={async () => {
          const w = completing?.workflow
          if (!completing || !w || !copies) return
          setSaving(true)
          try {
            await completeSeal(completing.id, copies, w.version, w.sha256)
            message.success('用印已登记')
            setCompleting(null)
            appActionRef.current?.reload()
          } finally { setSaving(false) }
        }}>
        {completing?.workflow && <Space direction="vertical">
          <div>请核对批准的定稿与实际用印文件。</div>
          <FilePreview name={completing.workflow.file_name} label={`V${completing.workflow.version} · ${completing.workflow.file_name}`}
            getFile={() => getSealDocument(completing.id, completing.workflow!.version)} />
          <label>实际用印份数 <InputNumber min={1} max={completing.copies} precision={0} value={copies} onChange={setCopies} /></label>
        </Space>}
      </Modal>
      {detail && <ApplicationDrawer row={detail} sealName={sealMap.get(detail.seal_id)?.name || `#${detail.seal_id}`} onClose={() => setDetail(null)} />}
      <SealEditModal open={sealOpen} editingId={editingSealId} onOpenChange={setSealOpen} onSuccess={async () => { await loadMaps(); sealActionRef.current?.reload() }} />
      <SealApplicationEditModal open={appOpen} editingId={editingAppId} onOpenChange={setAppOpen} onSuccess={() => appActionRef.current?.reload()} />
    </>
  )
}
