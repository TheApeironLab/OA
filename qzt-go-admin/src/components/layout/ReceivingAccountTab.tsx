import { useEffect, useState } from 'react'
import { Alert, App, Button, Form, Spin } from 'antd'
import { getMyAccount, saveMyAccount } from '../../services/oa'
import type { IReceivingAccount } from '../../types/oa'
import { AccountFields } from '../ReceivingAccount'

export default function ReceivingAccountTab() {
  const { message } = App.useApp()
  const [form] = Form.useForm<{ receiving_account: IReceivingAccount }>()
  const [isLoading, setIsLoading] = useState(true)
  const [isFailed, setIsFailed] = useState(false)
  const [isSaving, setIsSaving] = useState(false)

  useEffect(() => {
    let isActive = true
    getMyAccount().then(({ receiving_account }) => {
      if (isActive && receiving_account) {
        form.setFieldsValue({ receiving_account })
      }
    }).catch(() => {
      if (isActive) {
        setIsFailed(true)
      }
    }).finally(() => {
      if (isActive) {
        setIsLoading(false)
      }
    })
    return () => { isActive = false }
  }, [form])

  if (isFailed) {
    return <Alert type="error" message="收款账户加载失败，请重新打开收款账户页签" />
  }
  return (
    <Spin spinning={isLoading}>
      <Form layout="vertical" form={form} disabled={isLoading || isSaving} onFinish={async (values) => {
        setIsSaving(true)
        try {
          await saveMyAccount(values.receiving_account)
          message.success('收款账户已保存')
        } finally {
          setIsSaving(false)
        }
      }}>
        <Alert type="info" showIcon style={{ marginBottom: 20 }}
          message="新建报销单时自动带入此账户。修改后不影响已提交的报销单。" />
        <AccountFields isRequired />
        <Button type="primary" htmlType="submit" loading={isSaving}>保存收款账户</Button>
      </Form>
    </Spin>
  )
}
