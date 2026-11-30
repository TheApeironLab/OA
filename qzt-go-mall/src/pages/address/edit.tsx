import { useEffect, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { Button, Form, Input, Switch, TextArea, Toast } from 'antd-mobile'
import { createAddress, listAddresses, updateAddress } from '../../services/mall'
import type { AddressPayload } from '../../types/mall'

/** 新增/编辑收货地址(?id= 区分;保存后返回列表) */
export default function AddressEdit() {
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const editId = params.get('id') ? Number(params.get('id')) : null
  const [loading, setLoading] = useState(!!editId)
  const [saving, setSaving] = useState(false)
  const [isDefault, setIsDefault] = useState(false)
  const [form] = Form.useForm()

  // 编辑:地址簿无单条查询接口,拉列表后按 id 定位(上限 20 条,成本低)
  useEffect(() => {
    if (editId == null) return
    listAddresses()
      .then((list) => {
        const a = list.find((it) => it.id === editId)
        if (!a) {
          Toast.show({ content: '地址不存在,请重试' })
          navigate('/address', { replace: true })
          return
        }
        form.setFieldsValue({
          contact_name: a.contact_name,
          contact_phone: a.contact_phone,
          region: a.region,
          detail: a.detail,
        })
        setIsDefault(a.is_default === 1)
      })
      .catch(() => undefined) // 拦截器已 Toast
      .finally(() => setLoading(false))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [editId])

  const save = async (values: { contact_name?: string; contact_phone?: string; region?: string; detail?: string }) => {
    const payload: AddressPayload = {
      contact_name: String(values.contact_name || '').trim(),
      contact_phone: String(values.contact_phone || '').trim(),
      region: String(values.region || '').trim(),
      detail: String(values.detail || '').trim(),
      is_default: isDefault ? 1 : 0,
    }
    setSaving(true)
    try {
      if (editId == null) await createAddress(payload)
      else await updateAddress(editId, payload)
      Toast.show({ content: editId == null ? '地址已新增' : '地址已保存' })
      navigate('/address', { replace: true })
    } catch {
      // 拦截器已 Toast(手机号格式/超出上限等)
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="page">
      <div className="topbar">
        <a className="topbar-back" onClick={() => navigate(-1)}>
          ‹
        </a>
        <div className="topbar-title">{editId == null ? '新增地址' : '编辑地址'}</div>
        <div style={{ width: 26 }} />
      </div>

      {loading ? (
        <div style={{ padding: 16 }}>
          <div className="card" style={{ height: 220 }} />
        </div>
      ) : (
        <div style={{ padding: '10px 12px 0' }}>
          <div className="card">
            <Form
              layout="vertical"
              form={form}
              onFinish={save}
              footer={
                <Button
                  block
                  color="primary"
                  size="large"
                  loading={saving}
                  style={{
                    borderRadius: 999,
                    background: 'linear-gradient(135deg, var(--brand-500), var(--brand-700))',
                    border: 'none',
                    boxShadow: '0 4px 14px rgba(15,76,129,.35)',
                  }}
                  onClick={() => form.submit()}
                >
                  保存
                </Button>
              }
            >
              <Form.Item name="contact_name" label="联系人" rules={[{ required: true, message: '请填写联系人姓名' }]}>
                <Input placeholder="收货人姓名" maxLength={30} />
              </Form.Item>
              <Form.Item
                name="contact_phone"
                label="手机号"
                rules={[
                  { required: true, message: '请填写手机号' },
                  { pattern: /^1[3-9]\d{9}$/, message: '手机号格式不正确' },
                ]}
              >
                <Input type="tel" placeholder="11 位手机号" maxLength={11} clearable />
              </Form.Item>
              <Form.Item name="region" label="所在地区" rules={[{ required: true, message: '请填写省/市/区' }]}>
                <Input placeholder="如:浙江省 杭州市 西湖区" maxLength={60} />
              </Form.Item>
              <Form.Item name="detail" label="详细地址" rules={[{ required: true, message: '请填写详细地址' }]}>
                <TextArea placeholder="街道、门牌号、楼栋单元等" maxLength={120} rows={2} />
              </Form.Item>
              <Form.Item label="设为默认地址">
                <Switch checked={isDefault} onChange={(v) => setIsDefault(v)} />
              </Form.Item>
            </Form>
          </div>
          <div style={{ textAlign: 'center', color: 'var(--ink-3)', fontSize: 12, padding: '12px 24px' }}>
            最多可保存 20 条地址;首个新增的地址会自动设为默认
          </div>
        </div>
      )}
    </div>
  )
}
