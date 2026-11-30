import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Button, Dialog, Skeleton, Toast } from 'antd-mobile'
import { deleteAddress, listAddresses, setDefaultAddress } from '../../services/mall'
import { useUserStore } from '../../stores/user'
import type { MallAddress } from '../../types/mall'

/** 收货地址簿:卡片列表(默认徽标/设默认/编辑/删除),底部新增地址 */
export default function AddressList() {
  const navigate = useNavigate()
  const token = useUserStore((s) => s.token)
  const [addresses, setAddresses] = useState<MallAddress[]>([])
  const [loading, setLoading] = useState(true)
  const [actingId, setActingId] = useState<number | null>(null)

  const load = useCallback(() => {
    setLoading(true)
    listAddresses()
      .then(setAddresses)
      .catch(() => undefined) // 拦截器已 Toast
      .finally(() => setLoading(false))
  }, [])

  useEffect(() => {
    if (!token) {
      setLoading(false)
      return
    }
    load()
  }, [token, load])

  const markDefault = async (a: MallAddress) => {
    setActingId(a.id)
    try {
      await setDefaultAddress(a.id)
      Toast.show({ content: '已设为默认地址' })
      load()
    } catch {
      // 拦截器已 Toast
    } finally {
      setActingId(null)
    }
  }

  const remove = async (a: MallAddress) => {
    setActingId(a.id)
    try {
      await deleteAddress(a.id)
      Toast.show({ content: '地址已删除' })
      setAddresses((prev) => prev.filter((it) => it.id !== a.id))
    } catch {
      // 拦截器已 Toast
    } finally {
      setActingId(null)
    }
  }

  if (!token) {
    return (
      <div className="page">
        <div className="topbar">
          <a className="topbar-back" onClick={() => navigate(-1)}>
            ‹
          </a>
          <div className="topbar-title">收货地址</div>
          <div style={{ width: 26 }} />
        </div>
        <div style={{ padding: '40px 12px 0', textAlign: 'center' }}>
          <div style={{ fontSize: 15, color: 'var(--ink-2)' }}>登录后可管理收货地址</div>
          <Button
            block
            color="primary"
            size="large"
            style={{
              marginTop: 20,
              borderRadius: 999,
              background: 'linear-gradient(135deg, var(--brand-500), var(--brand-700))',
              border: 'none',
              boxShadow: '0 4px 14px rgba(15,76,129,.35)',
            }}
            onClick={() => navigate('/login', { state: { from: '/address' } })}
          >
            登录 / 注册
          </Button>
        </div>
      </div>
    )
  }

  return (
    <div className="page" style={{ paddingBottom: 84 }}>
      <div className="topbar">
        <a className="topbar-back" onClick={() => navigate(-1)}>
          ‹
        </a>
        <div className="topbar-title">收货地址</div>
        <div style={{ width: 26 }} />
      </div>

      {loading ? (
        <div style={{ padding: '14px 12px', display: 'flex', flexDirection: 'column', gap: 10 }}>
          <Skeleton animated style={{ '--height': 90, '--border-radius': 12 } as never} />
          <Skeleton animated style={{ '--height': 90, '--border-radius': 12 } as never} />
        </div>
      ) : addresses.length === 0 ? (
        <div className="empty-tip">
          还没有收货地址
          <div style={{ color: 'var(--ink-3)', fontSize: 12, marginTop: 6 }}>新增后下单时可直接选用,免得每次手填</div>
        </div>
      ) : (
        <div style={{ padding: '10px 12px 0', display: 'flex', flexDirection: 'column', gap: 10 }}>
          {addresses.map((a) => (
            <div key={a.id} className="card">
              <div style={{ display: 'flex', alignItems: 'center' }}>
                <span style={{ fontSize: 15, fontWeight: 600, color: 'var(--ink)' }}>{a.contact_name}</span>
                <span style={{ fontSize: 13, color: 'var(--ink-2)', marginLeft: 10 }}>{a.contact_phone}</span>
                {a.is_default === 1 && (
                  <span className="stock-tag" style={{ marginLeft: 8 }}>
                    默认
                  </span>
                )}
              </div>
              <div style={{ fontSize: 13, color: 'var(--ink-2)', marginTop: 5, lineHeight: 1.5 }}>
                {a.region} {a.detail}
              </div>
              <div
                style={{
                  display: 'flex',
                  justifyContent: 'flex-end',
                  gap: 16,
                  marginTop: 10,
                  paddingTop: 8,
                  borderTop: '1px dashed var(--line)',
                  fontSize: 13,
                }}
              >
                {a.is_default !== 1 && (
                  <a style={{ color: 'var(--ink-2)' }} onClick={() => actingId !== a.id && markDefault(a)}>
                    设为默认
                  </a>
                )}
                <a style={{ color: 'var(--brand-500)' }} onClick={() => navigate(`/address/edit?id=${a.id}`)}>
                  编辑
                </a>
                <a
                  style={{ color: 'var(--adm-color-danger)' }}
                  onClick={() =>
                    Dialog.confirm({
                      title: '删除地址',
                      content: '确认删除该收货地址?',
                      confirmText: '删除',
                      onConfirm: () => remove(a),
                    })
                  }
                >
                  删除
                </a>
              </div>
            </div>
          ))}
        </div>
      )}

      <div className="bottom-bar">
        <Button
          block
          color="primary"
          size="large"
          style={{
            borderRadius: 999,
            background: 'linear-gradient(135deg, var(--brand-500), var(--brand-700))',
            border: 'none',
            boxShadow: '0 4px 14px rgba(15,76,129,.35)',
          }}
          onClick={() => navigate('/address/edit')}
        >
          新增地址
        </Button>
      </div>
    </div>
  )
}
