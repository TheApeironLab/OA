import { useEffect, useRef, useState } from 'react'
import type { CSSProperties } from 'react'
import { App, Button, Checkbox, Form, Input, Spin } from 'antd'
import { ArrowRightOutlined, DingtalkOutlined, WechatOutlined } from '@ant-design/icons'
import { QRCodeSVG } from 'qrcode.react'
import { useNavigate } from 'react-router-dom'
import {
  exchangeVasiLogin,
  fetchUserInfo,
  getWecomLoginQrcode,
  isVasiLoginEnabled,
  listEnabledOauth,
  login,
  pollWecomLoginStatus,
  vasiLoginUrl,
} from '../../services/auth'
import { getSiteConfig } from '../../services/system'
import { BUNDLED_LOGO, DEFAULT_SITE_NAME, siteLogo } from '../../config/brand'
import { useAuthStore } from '../../stores/auth'
import type { LoginResult } from '../../types'
import './login.css'

interface LoginForm {
  username: string
  password: string
  remember?: boolean
}

type ScanStatus = 'loading' | 'waiting' | 'expired'

/** 记住登录:仅记住用户名(密码不落盘) */
const REMEMBER_KEY = 'qzt-go-admin:remember-username'
const VASI_POPUP_RESULT = 'qzt-go-admin:vasi-popup-result'
const VASI_DENIED = '此账号暂未获得 OA 访问权限，请联系管理员'
const VASI_FAILED = 'Vasi 登录未完成，请重试'

/** 钉钉/飞书扫码登录入口:后端 302 到对应平台扫码页,扫码回调后回到 /#/oauth/callback */
const DINGTALK_QR_URL = '/prod-api/enterprise/oauth/dingtalk/qr'
const FEISHU_QR_URL = '/prod-api/enterprise/oauth/feishu/qr'

/** 飞书品牌图标(@ant-design/icons 无内置,取自字节 IconPark「Lark」轮廓标,currentColor 填充) */
function FeishuIcon({ style }: { style?: CSSProperties }) {
  return (
    <svg viewBox="0 0 48 48" width="1em" height="1em" style={style} aria-hidden="true" focusable="false">
      <path
        fill="currentColor"
        fillRule="evenodd"
        clipRule="evenodd"
        d="M41.072 5.994L3.31 16.52l9.075 9.294l8.414.146l9.683-9.44q-.384-.787-.384-1.318c0-.794.311-1.422.796-1.868q1.244-1.145 2.994-.342zm1.03.734L31.578 44.49l-9.294-9.075L22.137 27l9.375-9.518a2.54 2.54 0 0 0 1.664.495c.902-.05 1.485-.596 1.759-.917a2.35 2.35 0 0 0 .567-1.649a2.57 2.57 0 0 0-.52-1.464z"
      />
    </svg>
  )
}

export default function Login() {
  const { message } = App.useApp()
  const navigate = useNavigate()
  const [loading, setLoading] = useState(false)
  const [errText, setErrText] = useState('')
  const [vasiEnabled, setVasiEnabled] = useState(false)
  const [showPassword, setShowPassword] = useState(false)
  const [vasiPending, setVasiPending] = useState(false)
  const vasiHandled = useRef(false)
  const embedded = window.self !== window.top
  const [siteName, setSiteName] = useState(DEFAULT_SITE_NAME)
  const [logoUrl, setLogoUrl] = useState(BUNDLED_LOGO)
  const [icp, setIcp] = useState('')
  const [beian, setBeian] = useState('')
  const rememberedUsername = localStorage.getItem(REMEMBER_KEY) ?? ''

  // 第三方扫码登录渠道(登录卡内切换展示;企微出码轮询,钉钉/飞书跳平台扫码页)
  const [providers, setProviders] = useState<string[]>([])
  const [scanOpen, setScanOpen] = useState(false)
  const [qrUrl, setQrUrl] = useState('')
  const [scanStatus, setScanStatus] = useState<ScanStatus>('loading')
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null)

  const stopPolling = () => {
    if (pollRef.current) {
      clearInterval(pollRef.current)
      pollRef.current = null
    }
  }

  // 拉取站点配置 + 检查已启用的第三方扫码渠道(企微/钉钉/飞书)
  useEffect(() => {
    getSiteConfig().then((cfg) => {
      if (cfg.site_name) setSiteName(cfg.site_name)
      setLogoUrl(siteLogo(cfg.logo_url))
      setIcp(cfg.icp_beian || '')
      setBeian(cfg.public_security_beian || '')
    }).catch(() => {})
    listEnabledOauth().then(setProviders)
    isVasiLoginEnabled().then(setVasiEnabled).catch(() => {})
    return () => stopPolling()
  }, [])

  useEffect(() => {
    if (!vasiPending) return
    const onResult = (event: StorageEvent) => {
      if (event.key !== VASI_POPUP_RESULT || !event.newValue) return
      const status = event.newValue.split(':', 1)[0]
      if (status === 'ready') {
        window.location.replace('/')
        return
      }
      setVasiPending(false)
      setErrText(status === 'denied' ? VASI_DENIED : VASI_FAILED)
    }
    window.addEventListener('storage', onResult)
    return () => window.removeEventListener('storage', onResult)
  }, [vasiPending])

  useEffect(() => {
    const params = new URLSearchParams(window.location.search)
    const status = params.get('vasi')
    if (!status || vasiHandled.current) return
    vasiHandled.current = true
    const popup = params.get('popup') === '1'
    const report = (result: string) => {
      if (popup) localStorage.setItem(VASI_POPUP_RESULT, `${result}:${Date.now()}`)
    }
    const fail = (result: string) => {
      report(result)
      setVasiPending(false)
      setErrText(result === 'denied' ? VASI_DENIED : VASI_FAILED)
      window.history.replaceState(null, '', '/login')
    }
    const flow = params.get('flow')
    if (status !== 'ready' || !flow) {
      fail(status)
      return
    }
    setVasiPending(true)
    exchangeVasiLogin(flow).then(() => {
      report('ready')
      if (popup) window.close()
      window.location.replace('/')
    }).catch(() => fail('error'))
  }, [])

  const wecomEnabled = providers.includes('wecom')
  const dingtalkEnabled = providers.includes('dingtalk')
  const feishuEnabled = providers.includes('feishu')

  const onFinish = async (values: LoginForm) => {
    setErrText('')
    if (values.remember) {
      localStorage.setItem(REMEMBER_KEY, values.username.trim())
    } else {
      localStorage.removeItem(REMEMBER_KEY)
    }
    setLoading(true)
    try {
      await login(values.username.trim(), values.password)
      await fetchUserInfo()
      navigate('/', { replace: true })
    } catch (e) {
      setErrText(e instanceof Error ? e.message : '登录失败')
    } finally {
      setLoading(false)
    }
  }

  const startPolling = (state: string) => {
    let count = 0
    pollRef.current = setInterval(async () => {
      count += 1
      if (count > 150) {
        // 5 分钟(150 次 × 2s)超时
        stopPolling()
        setScanStatus('expired')
        return
      }
      try {
        const res = await pollWecomLoginStatus(state)
        if (res.status === 'success' && res.access_token && res.refresh_token) {
          stopPolling()
          useAuthStore.getState().setTokens({
            access_token: res.access_token,
            refresh_token: res.refresh_token,
            access_expire: res.access_expire ?? 0,
          } as LoginResult)
          await fetchUserInfo()
          setScanOpen(false)
          message.success('登录成功')
          navigate('/', { replace: true })
        } else if (res.status === 'expired') {
          stopPolling()
          setScanStatus('expired')
        } else if (res.status === 'error') {
          stopPolling()
          setScanOpen(false)
          message.error(res.message || '登录失败')
        }
      } catch {
        // 单次轮询失败忽略,继续等待
      }
    }, 2000)
  }

  const openWecomScan = async () => {
    setScanOpen(true)
    setScanStatus('loading')
    setQrUrl('')
    stopPolling()
    try {
      const { url, state } = await getWecomLoginQrcode('scan')
      setQrUrl(url)
      setScanStatus('waiting')
      startPolling(state)
    } catch (e) {
      message.error(e instanceof Error ? e.message : '获取二维码失败')
      setScanOpen(false)
    }
  }

  const closeScan = () => {
    stopPolling()
    setScanOpen(false)
  }

  return (
    <div className="login-wrap">
      <main className="login-panel">
        <div className="login-brand">
          <img src={logoUrl} alt="" className="qzt-brand-logo" width={32} height={30} />
          <span>{siteName}</span>
        </div>
        <section className="login-form-box" aria-labelledby="oa-login-title">
          <h1 id="oa-login-title">登录工作台</h1>
          <p className="login-form-sub">{vasiEnabled ? '使用智栖账号处理审批、报销和日常办公。' : '使用企业账号进入办公工作台。'}</p>

          {!scanOpen ? (
            <>
              <div className={errText ? 'login-err show' : 'login-err'} role="alert">
                {errText}
              </div>
              {vasiEnabled && (
                <>
                  <Button
                    type="primary"
                    block
                    size="large"
                    href={vasiLoginUrl + (embedded ? '?popup=1' : '')}
                    target={embedded ? '_blank' : undefined}
                    rel={embedded ? 'noopener' : undefined}
                    onClick={() => {
                      setErrText('')
                      setVasiPending(true)
                    }}
                  >
                    使用 Vasi 账号登录 <ArrowRightOutlined aria-hidden="true" />
                  </Button>
                  {vasiPending && <p className="login-status" role="status">{embedded ? '请在打开的窗口中完成登录' : '正在连接 Vasi…'}</p>}
                  <button
                    className="login-password-toggle"
                    type="button"
                    aria-expanded={showPassword}
                    aria-controls="oa-password-form"
                    onClick={() => setShowPassword((open) => !open)}
                  >
                    使用 OA 账号
                  </button>
                </>
              )}
              <div id="oa-password-form" hidden={vasiEnabled && !showPassword}>
                <Form<LoginForm>
                  size="large"
                  initialValues={{ username: rememberedUsername, password: '', remember: true }}
                  onFinish={onFinish}
                >
                  <Form.Item name="username" rules={[{ required: true, message: '请输入账号' }]} style={{ marginBottom: 16 }}>
                    <Input aria-label="账号" placeholder="账号" autoComplete="username" />
                  </Form.Item>
                  <Form.Item name="password" rules={[{ required: true, message: '请输入密码' }]} style={{ marginBottom: 4 }}>
                    <Input.Password aria-label="密码" placeholder="密码" autoComplete="current-password" />
                  </Form.Item>
                  <div className="login-aux">
                    <Form.Item name="remember" valuePropName="checked" noStyle>
                      <Checkbox>记住账号</Checkbox>
                    </Form.Item>
                    <Button
                      type="link"
                      size="small"
                      style={{ padding: 0, height: 'auto' }}
                      onClick={() => message.info('请联系企业管理员重置密码')}
                    >
                      忘记密码？
                    </Button>
                  </div>
                  <Button type={vasiEnabled ? 'default' : 'primary'} htmlType="submit" block size="large" style={{ height: 42 }} loading={loading}>
                    登录
                  </Button>
                </Form>
              </div>

              {(wecomEnabled || dingtalkEnabled || feishuEnabled) && <div className="login-div">或</div>}
              {wecomEnabled && (
                <Button
                  block
                  size="large"
                  style={{ height: 42, fontSize: 14, marginBottom: dingtalkEnabled || feishuEnabled ? 8 : 0 }}
                  onClick={openWecomScan}
                >
                  <WechatOutlined style={{ color: '#07c160', fontSize: 18 }} />
                  企业微信扫码登录
                </Button>
              )}
              {dingtalkEnabled && (
                <Button
                  block
                  size="large"
                  title="跳转钉钉扫码页登录;平台未配置时后端会返回明确错误提示"
                  style={{ height: 42, fontSize: 14, marginBottom: feishuEnabled ? 8 : 0 }}
                  onClick={() => {
                    window.location.href = DINGTALK_QR_URL
                  }}
                >
                  <DingtalkOutlined style={{ color: '#0089ff', fontSize: 18 }} />
                  钉钉扫码登录
                </Button>
              )}
              {feishuEnabled && (
                <Button
                  block
                  size="large"
                  title="跳转飞书扫码页登录;平台未配置时后端会返回明确错误提示"
                  style={{ height: 42, fontSize: 14 }}
                  onClick={() => {
                    window.location.href = FEISHU_QR_URL
                  }}
                >
                  <FeishuIcon style={{ color: '#3370ff', fontSize: 18 }} />
                  飞书扫码登录
                </Button>
              )}
            </>
          ) : (
            <div className="login-qr">
              {scanStatus === 'loading' && (
                <div style={{ padding: '32px 0' }}>
                  <Spin />
                  <p className="login-qr-tip">正在生成二维码...</p>
                </div>
              )}
              {scanStatus === 'waiting' && qrUrl && (
                <>
                  <QRCodeSVG value={qrUrl} size={200} style={{ marginTop: 8 }} />
                  <p className="login-qr-tip">请使用企业微信「扫一扫」</p>
                </>
              )}
              {scanStatus === 'expired' && (
                <>
                  <p style={{ color: 'var(--ant-color-text-tertiary)', margin: '24px 0' }}>二维码已过期</p>
                  <Button type="primary" onClick={openWecomScan}>
                    刷新二维码
                  </Button>
                </>
              )}
              <Button type="text" style={{ marginTop: 8 }} onClick={closeScan}>
                返回账号登录
              </Button>
            </div>
          )}

        </section>
        {(icp || beian) && <p className="login-foot">{[icp, beian].filter(Boolean).join(' · ')}</p>}
      </main>
    </div>
  )
}
