import { useState } from 'react'
import { Button, Col, Form, Input, Row, Space, Typography } from 'antd'
import { EyeInvisibleOutlined, EyeOutlined } from '@ant-design/icons'
import type { IReceivingAccount } from '../types/oa'

export function AccountFields({ isRequired }: { isRequired: boolean }) {
  return (
    <Row gutter={16}>
      <Col xs={24} md={7}>
        <Form.Item name={['receiving_account', 'account_name']} label="银行开户名"
          rules={[{ required: isRequired, whitespace: true, message: '请输入银行开户名' }]}>
          <Input maxLength={100} placeholder="本人开户名" />
        </Form.Item>
      </Col>
      <Col xs={24} md={8}>
        <Form.Item name={['receiving_account', 'bank']} label="开户行"
          rules={[{ required: isRequired, whitespace: true, message: '请输入开户行' }]}>
          <Input maxLength={200} placeholder="银行及支行名称" />
        </Form.Item>
      </Col>
      <Col xs={24} md={9}>
        <Form.Item name={['receiving_account', 'account_no']} label="收款账号"
          normalize={(value: string) => value.replace(/\s/g, '')}
          rules={[
            { required: isRequired, message: '请输入收款账号' },
            { pattern: /^[0-9]{6,32}$/, message: '请输入 6 至 32 位数字' },
          ]}>
          <Input.Password autoComplete="off" inputMode="numeric" placeholder="本人银行账号" />
        </Form.Item>
      </Col>
    </Row>
  )
}

export function AccountNumber({ account }: { account: IReceivingAccount }) {
  const [isVisible, setIsVisible] = useState(false)
  if (!account.account_no) {
    return <>未填写</>
  }
  if (account.is_masked) {
    return <>{account.account_no}</>
  }
  const masked = '**** ' + account.account_no.slice(-4)
  return (
    <Space size={4} data-print-account={masked}>
      <Typography.Text copyable={{ text: account.account_no, tooltips: ['复制完整账号', '已复制'] }}>
        {isVisible ? account.account_no : masked}
      </Typography.Text>
      <Button type="text" size="small" aria-label={isVisible ? '隐藏收款账号' : '查看完整收款账号'}
        icon={isVisible ? <EyeInvisibleOutlined /> : <EyeOutlined />} onClick={() => setIsVisible(!isVisible)} />
    </Space>
  )
}
