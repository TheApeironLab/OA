import { useState } from 'react'
import { Button, Col, Form, Input, Row, Space, Typography } from 'antd'
import { EyeInvisibleOutlined, EyeOutlined } from '@ant-design/icons'
import type { IReceivingAccount } from '../types/oa'

export function AccountFields({ isRequired }: { isRequired: boolean }) {
  return (
    <Row gutter={16}>
      <Col xs={24} md={12}>
        <Form.Item name={['receiving_account', 'account_name']} label="收款人姓名"
          rules={[{ required: isRequired, whitespace: true, message: '请输入收款人姓名' }]}>
          <Input maxLength={100} placeholder="本人真实姓名" />
        </Form.Item>
      </Col>
      <Col xs={24} md={12}>
        <Form.Item name={['receiving_account', 'bank_name']} label="所属银行"
          rules={[{ required: isRequired, whitespace: true, message: '请输入所属银行' }]}>
          <Input maxLength={100} placeholder="如：招商银行" />
        </Form.Item>
      </Col>
      <Col xs={24} md={12}>
        <Form.Item name={['receiving_account', 'bank']} label="开户行"
          rules={[{ required: isRequired, whitespace: true, message: '请输入开户行' }]}>
          <Input maxLength={200} placeholder="开户支行，如：北京中关村支行" />
        </Form.Item>
      </Col>
      <Col xs={24} md={12}>
        <Form.Item name={['receiving_account', 'account_no']} label="银行卡号"
          normalize={(value: string) => value.replace(/\s/g, '')}
          rules={[
            { required: isRequired, message: '请输入银行卡号' },
            { pattern: /^[0-9]{6,32}$/, message: '请输入 6 至 32 位数字' },
          ]}>
          <Input.Password autoComplete="off" inputMode="numeric" placeholder="本人银行卡号" />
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
      <Typography.Text copyable={{ text: account.account_no, tooltips: ['复制完整卡号', '已复制'] }}>
        {isVisible ? account.account_no : masked}
      </Typography.Text>
      <Button type="text" size="small" aria-label={isVisible ? '隐藏银行卡号' : '查看完整银行卡号'}
        icon={isVisible ? <EyeInvisibleOutlined /> : <EyeOutlined />} onClick={() => setIsVisible(!isVisible)} />
    </Space>
  )
}
