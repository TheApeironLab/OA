import ResizableDrawer from '../components/ResizableDrawer'
import { useEffect, useMemo, useState, Suspense } from 'react'
import { Avatar, Button, Descriptions, Divider, Drawer, Dropdown, Grid, Modal, Result, Spin, Tag, Timeline, Tooltip, theme as antdTheme, Watermark } from 'antd'
import {
  LogoutOutlined,
  SettingOutlined,
  UserOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  MenuOutlined,
  HistoryOutlined,
  InfoCircleOutlined,
  PhoneOutlined,
  MailOutlined,
  EnvironmentOutlined,
  ClockCircleOutlined,
  FullscreenOutlined,
  FullscreenExitOutlined,
} from '@ant-design/icons'
import { Link, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useAuthStore } from '../stores/auth'
import { fetchUserInfo, logout } from '../services/auth'
import { getSiteConfig, getVersion } from '../services/system'
import type { SysMenu, SysSiteConfig, SystemVersionInfo } from '../types'
import { CHANGELOG } from '../config/changelog'
import { resolveSiteName, siteLogo } from '../config/brand'
import ErrorBoundary from '../components/ErrorBoundary'
import MessageBox from '../components/layout/MessageBox'
import NotificationHandler from '../components/layout/NotificationHandler'
import LayoutSettings from '../components/layout/LayoutSettings'
import TabBar from '../components/layout/TabBar'
import HelpGuide from '../components/layout/HelpGuide'
import AiFloatChat from '../components/AiFloatChat'
import NotFound from '../pages/error/404'
import { buildPageMap } from '../router/pages'
import { useSettingsStore } from '../stores/settings'
import { useTabsStore } from '../stores/tabs'
import { findChain, visibleMenus } from '../utils/menu'

import WorkspaceNav from './WorkspaceNav'
import './basic-layout.css'

/** 菜单树中第一个可跳转的叶子路径 */
function firstLeafPath(menu: SysMenu): string | null {
  if (menu.type === 1 && menu.path) return menu.path
  for (const child of visibleMenus(menu.children)) {
    const p = firstLeafPath(child)
    if (p) return p
  }
  return null
}

/** 判断是否为「后台设置」模块(路径以 /system 开头) */
function isSystemModule(menu: SysMenu): boolean {
  if (menu.path?.startsWith('/system')) return true
  return (menu.children ?? []).some(isSystemModule)
}

/** 站点信息子集:顶栏 logo/名称 + 「关于系统」联系方式 */
type SiteCfgLite = Pick<
  SysSiteConfig,
  'site_name' | 'logo_url' | 'contact_phone' | 'contact_email' | 'contact_address' | 'work_hours'
>

/** 模块级缓存:布局重复挂载(登录跳转等)时避免闪烁 */
let siteCfgCache: SiteCfgLite | null = null

export default function BasicLayout() {
  const navigate = useNavigate()
  const location = useLocation()
  const userLoaded = useAuthStore((s) => s.userLoaded)
  const menus = useAuthStore((s) => s.menus)
  const profile = useAuthStore((s) => s.profile)
  // 水印文案:昵称(用户名),同全局用户下拉展示格式;profile 未加载时不渲染水印
  const wmText = profile ? `${profile.nickname || profile.username}(${profile.username})` : ''
  /** 多 Tab 模式:Tab 列表/挂载记录/刷新计数(keep-alive 渲染用) */
  const multiTab = useSettingsStore((s) => s.multiTab)
  /** 内容全屏:隐藏顶栏/侧栏/Tab 栏,只留内容区(Esc 退出) */
  const contentFullscreen = useSettingsStore((s) => s.contentFullscreen)
  const toggleContentFullscreen = useSettingsStore((s) => s.toggleContentFullscreen)
  /** 页面水印开关:内容区平铺当前登录用户,防截屏外传溯源 */
  const watermark = useSettingsStore((s) => s.watermark)
  // 水印字色随明暗模式切换(深色下黑字不可见)
  const isDark = useSettingsStore((s) => (s.themeMode === 'auto' ? s.systemDark : s.themeMode === 'dark'))
  const tabs = useTabsStore((s) => s.tabs)
  const tabMounted = useTabsStore((s) => s.mounted)
  const refreshSeq = useTabsStore((s) => s.refreshSeq)
  const openTab = useTabsStore((s) => s.open)
  /** antd 设计令牌:联系方式图标跟随主题色 */
  const { token } = antdTheme.useToken()
  const [loading, setLoading] = useState(!userLoaded)
  const [error, setError] = useState(false)
  const mobile = Grid.useBreakpoint().md === false
  const [navCollapsed, setNavCollapsed] = useState(false)
  const [mobileNavOpen, setMobileNavOpen] = useState(false)
  /** 站点信息:顶栏 logo/名称取自「系统设置-站点信息」,未配置时回退默认样式 */
  const [siteCfg, setSiteCfg] = useState<SiteCfgLite | null>(siteCfgCache)
  /** 「关于系统」弹窗:每次打开重新拉取版本信息 */
  const [aboutOpen, setAboutOpen] = useState(false)
  /** 「版本说明」抽屉:时间轴展示各版本新增功能与修复 */
  const [changelogOpen, setChangelogOpen] = useState(false)
  const [verInfo, setVerInfo] = useState<SystemVersionInfo | null>(null)
  const [verErr, setVerErr] = useState(false)

  useEffect(() => {
    if (siteCfgCache) return
    getSiteConfig()
      .then((cfg) => {
        siteCfgCache = {
          site_name: cfg.site_name,
          logo_url: cfg.logo_url,
          contact_phone: cfg.contact_phone,
          contact_email: cfg.contact_email,
          contact_address: cfg.contact_address,
          work_hours: cfg.work_hours,
        }
        setSiteCfg(siteCfgCache)
      })
      .catch(() => {})
  }, [])

  const load = () => {
    setLoading(true)
    setError(false)
    fetchUserInfo()
      .catch(() => setError(true))
      .finally(() => setLoading(false))
  }

  useEffect(() => {
    if (!userLoaded) load()
  }, [userLoaded])

  const allModules = useMemo(() => visibleMenus(menus), [menus])
  const systemModule = allModules.find(isSystemModule)

  /** 当前路径命中的菜单链 */
  const chain = useMemo(() => findChain(allModules, location.pathname), [allModules, location.pathname])

  /** Tab 面板的 path → 页面组件映射(组件走全局 lazy 缓存,实例稳定保证 keep-alive) */
  const pageMap = useMemo(() => buildPageMap(menus), [menus])

  // 进入新页面时打开对应 Tab('/' 由 index 路由重定向到 /dashboard,不作为 Tab)
  useEffect(() => {
    if (multiTab && location.pathname !== '/') openTab(location.pathname)
  }, [multiTab, location.pathname, openTab])

  const isHome = location.pathname === '/' || location.pathname === '/dashboard'

  // 内容全屏时按 Esc 退出
  useEffect(() => {
    if (!contentFullscreen) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') toggleContentFullscreen()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [contentFullscreen, toggleContentFullscreen])

  const goModule = (module: SysMenu) => {
    const path = firstLeafPath(module)
    if (path) navigate(path)
  }

  /** 打开「关于系统」弹窗并加载版本信息 */
  const openAbout = () => {
    setAboutOpen(true)
    setVerInfo(null)
    setVerErr(false)
    getVersion()
      .then(setVerInfo)
      .catch(() => setVerErr(true))
  }

  /** 打开「版本说明」抽屉(时间轴);顺带刷新运行版本用于「当前运行」标记 */
  const openChangelog = () => {
    setChangelogOpen(true)
    if (!verInfo) {
      getVersion()
        .then(setVerInfo)
        .catch(() => {})
    }
  }

  /** 页面级 Suspense 兜底(多 Tab 面板与单页模式共用) */
  const pageLoading = (
    <div style={{ display: 'flex', justifyContent: 'center', paddingTop: 120 }}>
      <Spin size="large" />
    </div>
  )

  if (loading) {
    return (
      <div style={{ height: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Spin size="large" tip="加载用户信息...">
          <div style={{ width: 200, height: 60 }} />
        </Spin>
      </div>
    )
  }

  if (error) {
    return (
      <Result
        status="error"
        title="用户信息加载失败"
        subTitle="请检查网络后重试"
        extra={
          <Button type="primary" onClick={load}>
            重新加载
          </Button>
        }
      />
    )
  }

  const account = (
    <Dropdown
      placement="topLeft"
      trigger={['click']}
      menu={{
        items: [
          { key: 'profile', icon: <UserOutlined />, label: '个人中心' },
          ...(systemModule ? [{ key: 'settings', icon: <SettingOutlined />, label: '后台设置' }] : []),
          { type: 'divider' },
          { key: 'changelog', icon: <HistoryOutlined />, label: '版本说明' },
          { key: 'about', icon: <InfoCircleOutlined />, label: '关于系统' },
          { key: 'logout', icon: <LogoutOutlined />, label: '退出登录', danger: true },
        ],
        onClick: async ({ key }) => {
          setMobileNavOpen(false)
          if (key === 'profile') {
            navigate('/profile')
          } else if (key === 'settings' && systemModule) {
            goModule(systemModule)
          } else if (key === 'changelog') {
            openChangelog()
          } else if (key === 'about') {
            openAbout()
          } else if (key === 'logout') {
            await logout()
            navigate('/login', { replace: true })
          }
        },
      }}
    >
      <button className="qzt-account" type="button" aria-label="账户菜单">
        <Avatar size={28} src={profile?.avatar || undefined} className="qzt-account-avatar">
          {(profile?.nickname || profile?.username || '?').slice(0, 1).toUpperCase()}
        </Avatar>
        {(mobile || !navCollapsed) && <span>{profile?.nickname || profile?.username}</span>}
      </button>
    </Dropdown>
  )

  const siteName = resolveSiteName(siteCfg?.site_name)
  const workspaceNav = (
    <WorkspaceNav
      modules={allModules}
      chain={chain}
      isHome={isHome}
      collapsed={!mobile && navCollapsed}
      siteName={siteName}
      logoUrl={siteLogo(siteCfg?.logo_url)}
      account={account}
      onNavigate={() => setMobileNavOpen(false)}
    />
  )

  return (
    <div className={`qzt-layout${contentFullscreen ? ' is-fullscreen' : ''}`}>
      <a className="qzt-skip-link" href="#qzt-main">跳到主要内容</a>
      {!contentFullscreen && (mobile ? (
        <Drawer
          title="应用导航"
          placement="left"
          width={260}
          open={mobileNavOpen}
          onClose={() => setMobileNavOpen(false)}
          styles={{ body: { padding: 0, display: 'flex' } }}
        >
          {workspaceNav}
        </Drawer>
      ) : (
        <aside className={`qzt-sidebar${navCollapsed ? ' is-collapsed' : ''}`}>
          {workspaceNav}
        </aside>
      ))}
      <div className="qzt-workspace">
        <header className="qzt-header">
          <Tooltip title={mobile ? '打开侧栏' : navCollapsed ? '展开侧栏' : '收起侧栏'}>
            <button
              className="qzt-header-icon-btn"
              type="button"
              aria-label={mobile ? '打开侧栏' : navCollapsed ? '展开侧栏' : '收起侧栏'}
              aria-expanded={mobile ? mobileNavOpen : !navCollapsed}
              onClick={() => mobile ? setMobileNavOpen(true) : setNavCollapsed((collapsed) => !collapsed)}
            >
              {mobile ? <MenuOutlined /> : navCollapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
            </button>
          </Tooltip>
          {chain?.module && !isHome ? (
            <nav className="qzt-breadcrumb" aria-label="面包屑">
              {chain.module.id !== chain.leaf.id && (
                <>
                  <Link to={firstLeafPath(chain.module) ?? '/dashboard'}>{chain.module.name}</Link>
                  <span aria-hidden="true">/</span>
                </>
              )}
              {chain.group && (
                <>
                  <Link to={firstLeafPath(chain.group) ?? '/dashboard'}>{chain.group.name}</Link>
                  <span aria-hidden="true">/</span>
                </>
              )}
              <span aria-current="page">{chain.leaf.name}</span>
            </nav>
          ) : mobile && <span className="qzt-mobile-title">{siteName}</span>}
          <div className="qzt-header-right">
            <Tooltip title="内容全屏">
              <button
                className="qzt-header-icon-btn"
                type="button"
                aria-label="内容全屏"
                onClick={toggleContentFullscreen}
              >
                <FullscreenOutlined />
              </button>
            </Tooltip>
            <MessageBox />
            <LayoutSettings />
            <HelpGuide />
          </div>
        </header>
        {contentFullscreen && (
          <Button
            className="qzt-exit-fullscreen"
            icon={<FullscreenExitOutlined />}
            aria-label="退出内容全屏"
            title="退出内容全屏（Esc）"
            onClick={toggleContentFullscreen}
          />
        )}
        {/* 页面水印:接管 .qzt-content 原本的 flex 位置(包装层 flex:1),内容=当前登录用户 */}
        <Watermark
          className="qzt-watermark"
          content={watermark && wmText ? wmText : ''}
          style={{ flex: 1, minWidth: 0, display: 'flex', flexDirection: 'column' }}
          font={{ fontSize: 14, color: isDark ? 'rgba(255,255,255,0.06)' : 'rgba(0,0,0,0.045)' }}
          gap={[140, 140]}
          zIndex={9}
        >
          <main id="qzt-main" tabIndex={-1} className={`qzt-content${multiTab ? ' with-tabs' : ''}`}>
            {/* '/' 仍走 Outlet:让 index 路由的 <Navigate to="/dashboard"> 完成重定向后再进多 Tab 渲染 */}
            {multiTab && location.pathname !== '/' ? (
              <>
                <TabBar />
                {/* open 生效前的一帧把当前页临时并入渲染,避免新 Tab 首帧空白 */}
                {(tabs.includes(location.pathname) || location.pathname === '/'
                  ? tabs
                  : [...tabs, location.pathname]
                ).map((path) => {
                  // 持久化恢复但本会话未访问过的 Tab 先不挂载,首次激活时再挂载,
                  // 避免刷新页面时所有恢复的 Tab 同时发起数据请求
                  if (!tabMounted.includes(path) && path !== location.pathname) return null
                  const Page = pageMap.get(path)
                  return (
                    <div
                      key={`${path}#${refreshSeq[path] ?? 0}`}
                      className="qzt-tabpane"
                      style={{ display: path === location.pathname ? undefined : 'none' }}
                    >
                      <ErrorBoundary>
                        <Suspense fallback={pageLoading}>
                          {/* 菜单下线等导致映射缺失时兜底 404 */}
                          {Page ? <Page /> : <NotFound />}
                        </Suspense>
                      </ErrorBoundary>
                    </div>
                  )
                })}
              </>
            ) : (
              <>
                <ErrorBoundary>
                  <Suspense fallback={pageLoading}>
                    <Outlet />
                  </Suspense>
                </ErrorBoundary>
              </>
            )}
          </main>
        </Watermark>
      </div>

      {/* 版本说明:时间轴展示各版本新增功能与修复(CHANGELOG 最新在前;运行版本绿色高亮) */}
      <ResizableDrawer
        drawerKey="release-notes"
        title="版本说明"
        open={changelogOpen}
        width={680}
        onClose={() => setChangelogOpen(false)}
        styles={{ body: { paddingInline: 20 } }}
      >
        <Timeline
          items={CHANGELOG.map((e) => {
            const running = verInfo?.version === e.version
            return {
              color: running ? 'green' : 'blue',
              children: (
                <div style={{ paddingBottom: 8 }}>
                  <div>
                    <Tag color={running ? 'success' : 'processing'} style={{ fontFamily: 'monospace' }}>
                      {e.version}
                    </Tag>
                    <span style={{ color: token.colorTextTertiary, fontSize: 12 }}>{e.date}</span>
                    {running && <Tag color="green" style={{ marginLeft: 4 }}>当前运行</Tag>}
                  </div>
                  <div style={{ margin: '4px 0 6px', fontWeight: 600 }}>{e.title}</div>
                  {e.features.length > 0 && (
                    <div style={{ marginBottom: 4 }}>
                      <Tag color="success">新增</Tag>
                      {e.features.map((f, i) => (
                        <div key={i} style={{ fontSize: 13, lineHeight: '20px' }}>· {f}</div>
                      ))}
                    </div>
                  )}
                  {e.fixes.length > 0 && (
                    <div>
                      <Tag color="warning">修复</Tag>
                      {e.fixes.map((f, i) => (
                        <div key={i} style={{ color: token.colorTextSecondary, fontSize: 13, lineHeight: '20px' }}>· {f}</div>
                      ))}
                    </div>
                  )}
                </div>
              ),
            }
          })}
        />
        <Divider plain style={{ margin: '4px 0 12px' }} />
        <div style={{ color: token.colorTextTertiary, fontSize: 12 }}>
          仅收录主要变更;运行版本以后端构建为准,「关于系统」可查看完整构建信息。
        </div>
      </ResizableDrawer>

      {/* 关于系统:展示后端构建版本信息(来自免鉴权接口 /system/version) */}
      <Modal
        title="关于系统"
        open={aboutOpen}
        footer={null}
        width={440}
        onCancel={() => setAboutOpen(false)}
      >
        {verErr ? (
          <Result status="warning" title="版本信息加载失败" style={{ padding: '24px 0' }} />
        ) : verInfo ? (
          <Descriptions column={1} size="small" bordered>
            <Descriptions.Item label="系统版本">{verInfo.version}</Descriptions.Item>
            <Descriptions.Item label="Git 提交">{verInfo.git_commit}</Descriptions.Item>
            <Descriptions.Item label="构建时间">{verInfo.build_time}</Descriptions.Item>
            <Descriptions.Item label="Go 版本">{verInfo.go_version}</Descriptions.Item>
          </Descriptions>
        ) : (
          <div style={{ display: 'flex', justifyContent: 'center', padding: 32 }}>
            <Spin />
          </div>
        )}

        {/* 联系方式:取自「系统设置-站点信息」,字段全部为空时整段隐藏(适配私有化部署) */}
        {siteCfg && (siteCfg.contact_phone || siteCfg.contact_email || siteCfg.contact_address || siteCfg.work_hours) && (
          <>
            <Divider plain style={{ margin: '16px 0 12px' }}>
              联系我们
            </Divider>
            <div className="about-contact">
              {siteCfg.contact_phone && (
                <div className="about-contact-item">
                  <PhoneOutlined style={{ color: token.colorPrimary }} />
                  <span className="k">电话</span>
                  <span>{siteCfg.contact_phone}</span>
                </div>
              )}
              {siteCfg.contact_email && (
                <div className="about-contact-item">
                  <MailOutlined style={{ color: token.colorPrimary }} />
                  <span className="k">邮箱</span>
                  <span>{siteCfg.contact_email}</span>
                </div>
              )}
              {siteCfg.contact_address && (
                <div className="about-contact-item">
                  <EnvironmentOutlined style={{ color: token.colorPrimary }} />
                  <span className="k">地址</span>
                  <span>{siteCfg.contact_address}</span>
                </div>
              )}
              {siteCfg.work_hours && (
                <div className="about-contact-item">
                  <ClockCircleOutlined style={{ color: token.colorPrimary }} />
                  <span className="k">服务时间</span>
                  <span>{siteCfg.work_hours}</span>
                </div>
              )}
            </div>
          </>
        )}
      </Modal>

      {/* 全局 AI 悬浮球(P34):ai.enabled=0 时组件内部不渲染;/bigscreen 不进本布局天然无球 */}
      <AiFloatChat />

      <NotificationHandler />
    </div>
  )
}
