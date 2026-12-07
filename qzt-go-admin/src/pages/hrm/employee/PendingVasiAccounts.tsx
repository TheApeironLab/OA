import { useRef, useState } from 'react'
import { Button, Empty, Space } from 'antd'
import { ProTable, type ActionType, type ProColumns } from '@ant-design/pro-components'
import Auth from '../../../components/Auth'
import { listPendingVasiAccounts } from '../../../services/hrm'
import type { PendingVasiAccount } from '../../../types/hrm'

interface Props {
  revision: number
  onCreate: (member: PendingVasiAccount) => void
  onBind: (member: PendingVasiAccount) => void
}

export default function PendingVasiAccounts({ revision, onCreate, onBind }: Props) {
  const [emptyText, setEmptyText] = useState('没有符合条件的待建档成员')
  const actionRef = useRef<ActionType>(null)
  const columns: ProColumns<PendingVasiAccount>[] = [
    { title: '成员姓名', dataIndex: 'nickname', search: false, renderText: name => name || '未填写' },
    { title: '账号', dataIndex: 'username', search: false },
    { title: '姓名或账号', dataIndex: 'keyword', hideInTable: true },
    {
      title: '操作', valueType: 'option',
      render: (_, member) => <Space>
        <Auth perm="hrm:employee:add"><Button type="link" size="small" onClick={() => onCreate(member)}>新建档案</Button></Auth>
        <Auth perm="hrm:employee:edit"><Button type="link" size="small" onClick={() => onBind(member)}>关联已有档案</Button></Auth>
      </Space>,
    },
  ]
  return <ProTable<PendingVasiAccount> rowKey="id" columns={columns} actionRef={actionRef} params={{ revision }}
    pagination={{ defaultPageSize: 10, showSizeChanger: true }}
    request={async ({ current = 1, pageSize = 10, keyword }) => {
      const data = await listPendingVasiAccounts({ page: current, page_size: pageSize, keyword })
      setEmptyText(!keyword && data.directory_enabled === false
        ? '暂无待建档成员。本站尚未开启 Vasi 成员目录同步。'
        : '没有符合条件的待建档成员')
      return { data: data.list, total: data.total, success: true }
    }}
    locale={{ emptyText: <Empty description={emptyText} image={Empty.PRESENTED_IMAGE_SIMPLE} /> }} />
}
