import { useEffect, useRef, useState } from 'react'
import type { CSSProperties } from 'react'
import { App, Button, Checkbox, ConfigProvider, Form, Input, Spin, theme } from 'antd'
import { CheckOutlined, DingtalkOutlined, GlobalOutlined, WechatOutlined } from '@ant-design/icons'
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
import { BUNDLED_LOGO, DEFAULT_SITE_NAME, resolveSiteName, siteLogo } from '../../config/brand'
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
  const [authMode, setAuthMode] = useState<'loading' | 'sso' | 'local' | 'error'>('loading')
  const vasiEnabled = authMode === 'sso'
  const [language, setLanguage] = useState(() => localStorage.getItem('oa.login.language') === 'en' ? 'en' : 'zh')
  const t = (zh: string, en: string) => language === 'zh' ? zh : en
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
      setSiteName(resolveSiteName(cfg.site_name))
      setLogoUrl(siteLogo(cfg.logo_url))
      setIcp(cfg.icp_beian || '')
      setBeian(cfg.public_security_beian || '')
    }).catch(() => {})
    listEnabledOauth().then(setProviders)
    isVasiLoginEnabled().then((enabled) => setAuthMode(enabled ? 'sso' : 'local')).catch(() => setAuthMode('error'))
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

  const localMethods = authMode === 'local' || (vasiEnabled && showPassword)
  const features = [
    t('费用报销', 'Expense reimbursement'),
    t('采购与服务请款', 'Payment requests'),
    t('公章用印', 'Seal applications'),
  ]

  return (
    <ConfigProvider theme={{ algorithm: theme.darkAlgorithm, token: { colorPrimary: '#0066ba', colorPrimaryHover: '#167dcc', controlHeightLG: 48, borderRadius: 6 } }}>
      <main className="login-wrap" lang={language === 'en' ? 'en' : 'zh-CN'}>
        <header className="login-header">
          <div className="login-brand">
            <img src={logoUrl} alt="" width={64} height={36} />
            <span>{siteName}</span>
          </div>
          <label className="login-language">
            <GlobalOutlined aria-hidden="true" />
            <select aria-label={t('登录页语言', 'Login page language')} value={language} onChange={(event) => {
              setLanguage(event.target.value)
              localStorage.setItem('oa.login.language', event.target.value)
            }}>
              <option value="zh">中文</option>
              <option value="en">English</option>
            </select>
          </label>
        </header>
        <div className="login-body">
          <aside className="login-intro">
            <h2>{t('办公审批', 'Office approvals')}</h2>
            <p>{t('提交申请、处理待办，查看每一步的办理进度。', 'Submit requests, review approvals and track their progress.')}</p>
            <ul>{features.map((feature) => <li key={feature}><CheckOutlined aria-hidden="true" />{feature}</li>)}</ul>
          </aside>
          <section className="login-form-box" aria-labelledby="oa-login-title">
            <h1 id="oa-login-title">{t('欢迎使用', 'Welcome to')} {siteName}</h1>
            <p className="login-form-sub">{vasiEnabled
              ? t('使用 Apeiron 账号，进入办公工作台。', 'Sign in to your workspace with your Apeiron account.')
              : authMode === 'local' ? t('使用本站 OA 账号进入工作台。', 'Sign in with your local OA account.') : '\u00a0'}</p>
            {errText && <div className="login-err" role="alert">{errText === VASI_DENIED ? t(VASI_DENIED, 'This account has no OA access. Contact your administrator.') : errText === VASI_FAILED ? t(VASI_FAILED, 'Single sign-on did not finish. Try again.') : errText}</div>}
            {authMode === 'loading' && <div className="login-status" role="status"><Spin size="small" /> {t('正在确认登录方式…', 'Checking sign-in options…')}</div>}
            {authMode === 'error' && <div role="alert">
              <p>{t('暂时无法读取登录配置。', 'Sign-in settings are temporarily unavailable.')}</p>
              <Button block size="large" onClick={() => window.location.reload()}>{t('重试', 'Retry')}</Button>
            </div>}
            {!scanOpen && vasiEnabled && <>
              <Button
                type="primary" block size="large"
                href={vasiLoginUrl + (embedded ? '?popup=1' : '')}
                target={embedded ? '_blank' : undefined}
                rel={embedded ? 'noopener' : undefined}
                onClick={() => { setErrText(''); setVasiPending(true) }}
              >{t('统一登录', 'Single sign-on')}</Button>
              <p className="login-status" role="status">{vasiPending
                ? embedded ? t('请在打开的窗口中完成登录。', 'Finish signing in in the new window.') : t('正在连接统一登录…', 'Connecting to single sign-on…')
                : t('将前往 Apeiron 统一登录，完成后自动返回。', 'You will return here after signing in to Apeiron.')}</p>
              <button className="login-password-toggle" type="button" aria-expanded={showPassword} aria-controls="oa-password-form" onClick={() => setShowPassword(!showPassword)}>
                {showPassword ? t('收起其他登录方式', 'Hide other sign-in options') : t('其他登录方式', 'Other sign-in options')}
              </button>
            </>}
            <div id="oa-password-form" hidden={!localMethods}>
              {!scanOpen ? (<>
                <Form<LoginForm>
                  size="large"
                  initialValues={{ username: rememberedUsername, password: '', remember: true }}
                  onFinish={onFinish}
                >
                  <Form.Item name="username" rules={[{ required: true, message: t('请输入账号', 'Enter your username') }]} style={{ marginBottom: 16 }}>
                    <Input aria-label={t('账号', 'Username')} placeholder={t('账号', 'Username')} autoComplete="username" />
                  </Form.Item>
                  <Form.Item name="password" rules={[{ required: true, message: t('请输入密码', 'Enter your password') }]} style={{ marginBottom: 4 }}>
                    <Input.Password aria-label={t('密码', 'Password')} placeholder={t('密码', 'Password')} autoComplete="current-password" />
                  </Form.Item>
                  <div className="login-aux">
                    <Form.Item name="remember" valuePropName="checked" noStyle>
                      <Checkbox>{t('记住账号', 'Remember username')}</Checkbox>
                    </Form.Item>
                    <Button
                      type="link"
                      size="small"
                      style={{ padding: 0, height: 'auto' }}
                      onClick={() => message.info(t('请联系企业管理员重置密码', 'Contact your administrator to reset your password.'))}
                    >
                      {t('忘记密码？', 'Forgot password?')}
                    </Button>
                  </div>
                  <Button type={vasiEnabled ? 'default' : 'primary'} htmlType="submit" block size="large" loading={loading}>
                    {t('登录', 'Sign in')}
                  </Button>
                </Form>

              {(wecomEnabled || dingtalkEnabled || feishuEnabled) && <div className="login-div">{t('或', 'or')}</div>}
              {wecomEnabled && (
                <Button
                  block
                  size="large"
                  style={{ marginBottom: dingtalkEnabled || feishuEnabled ? 8 : 0 }}
                  onClick={openWecomScan}
                >
                  <WechatOutlined style={{ color: '#07c160', fontSize: 18 }} />
                  {t('企业微信扫码登录', 'Sign in with WeCom')}
                </Button>
              )}
              {dingtalkEnabled && (
                <Button
                  block
                  size="large"
                  title="跳转钉钉扫码页登录;平台未配置时后端会返回明确错误提示"
                  style={{ marginBottom: feishuEnabled ? 8 : 0 }}
                  onClick={() => {
                    window.location.href = DINGTALK_QR_URL
                  }}
                >
                  <DingtalkOutlined style={{ color: '#0089ff', fontSize: 18 }} />
                  {t('钉钉扫码登录', 'Sign in with DingTalk')}
                </Button>
              )}
              {feishuEnabled && (
                <Button
                  block
                  size="large"
                  title="跳转飞书扫码页登录;平台未配置时后端会返回明确错误提示"

                  onClick={() => {
                    window.location.href = FEISHU_QR_URL
                  }}
                >
                  <FeishuIcon style={{ color: '#3370ff', fontSize: 18 }} />
                  {t('飞书扫码登录', 'Sign in with Feishu')}
                </Button>
              )}
            </>
          ) : (
            <div className="login-qr">
              {scanStatus === 'loading' && (
                <div style={{ padding: '32px 0' }}>
                  <Spin />
                  <p className="login-qr-tip">{t('正在生成二维码...', 'Generating QR code…')}</p>
                </div>
              )}
              {scanStatus === 'waiting' && qrUrl && (
                <>
                  <QRCodeSVG value={qrUrl} size={200} style={{ marginTop: 8 }} />
                  <p className="login-qr-tip">{t('请使用企业微信「扫一扫」', 'Scan with WeCom')}</p>
                </>
              )}
              {scanStatus === 'expired' && (
                <>
                  <p style={{ color: 'var(--ant-color-text-tertiary)', margin: '24px 0' }}>{t('二维码已过期', 'QR code expired')}</p>
                  <Button type="primary" onClick={openWecomScan}>
                    {t('刷新二维码', 'Refresh QR code')}
                  </Button>
                </>
              )}
              <Button type="text" style={{ marginTop: 8 }} onClick={closeScan}>
                {t('返回账号登录', 'Back to account sign-in')}
              </Button>
            </div>
          )}

            </div>
          </section>
        </div>
        <footer className="login-foot">{siteName} / Apeiron Lab{(icp || beian) && ' · ' + [icp, beian].filter(Boolean).join(' · ')}</footer>
      </main>
    </ConfigProvider>
  )
}
