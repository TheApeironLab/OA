import { Suspense, useEffect } from 'react'
import { App as AntdApp, ConfigProvider, Spin, theme as antdTheme } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import { BrowserRouter } from 'react-router-dom'
import { resolveSiteName } from './config/brand'
import AppRoutes from './router'
import { fetchPublicConfigs } from './services/auth'
import { getSiteConfig } from './services/system'
import { useSettingsStore } from './stores/settings'
import { GuideProvider } from './components/guide/GuideProvider'

const fallback = (
  <div style={{ height: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
    <Spin size="large" />
  </div>
)

export default function App() {
  // 单字段订阅:任一设置变化只重渲染 App 本身(此处必要,ConfigProvider 需这些 token),
  // 避免无 selector 整体订阅导致 store 任意字段变更都触发重渲染
  const colorPrimary = useSettingsStore((s) => s.colorPrimary)
  const colorInfo = useSettingsStore((s) => s.colorInfo)
  const borderRadius = useSettingsStore((s) => s.borderRadius)
  // 外观模式三态:light/dark/auto;auto 由 store 里的 systemDark(prefers-color-scheme 实时值)派生,
  // selector 返回 boolean,仅在有效暗色翻转时重渲染
  const isDark = useSettingsStore((s) => (s.themeMode === 'auto' ? s.systemDark : s.themeMode === 'dark'))
  const compactMode = useSettingsStore((s) => s.compactMode)
  const colorWeak = useSettingsStore((s) => s.colorWeak)

  useEffect(() => {
    // 启动引导:公共配置可覆盖站点标题
    getSiteConfig().then((config) => {
      document.title = resolveSiteName(config.site_name)
    }).catch(() =>
      fetchPublicConfigs().then((configs) => {
        const title = configs.site_name || configs.app_title || configs.title
        document.title = resolveSiteName(title)
      }),
    )
  }, [])

  // 深色 / 色弱模式:给 body 挂 class,配合 basic-layout.css 适配自定义布局;
  // 同步 html[data-theme] 供第三方组件的暗色变量消费(frappe-gantt.css 用 html[data-theme=dark])
  useEffect(() => {
    document.body.classList.toggle('qzt-theme-dark', isDark)
    document.body.classList.toggle('qzt-theme-weak', colorWeak)
    document.documentElement.dataset.theme = isDark ? 'dark' : 'light'
  }, [isDark, colorWeak])

  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        // cssVar:全部 token 以 --ant-* CSS 变量落盘,页面内联样式可用 var() 引用并随明暗自动翻转
        cssVar: true,
        // algorithm 支持数组:基础(明/暗) + 可选叠加紧凑算法
        algorithm: [
          isDark ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
          ...(compactMode ? [antdTheme.compactAlgorithm] : []),
        ],
        token: {
          colorPrimary,
          colorInfo,
          borderRadius,
          colorBgLayout: isDark ? '#15191f' : '#f4f6f9',
          fontFamily:
            "'Inter',system-ui,-apple-system,'PingFang SC','Hiragino Sans GB','Microsoft YaHei',sans-serif",
        },
        components: {
          Button: { primaryShadow: 'none', defaultShadow: 'none' },
          Card: { headerHeight: compactMode ? 38 : 46, bodyPadding: compactMode ? 12 : 18 },
          Menu: { itemHeight: compactMode ? 31 : 36, subMenuItemBg: 'transparent', collapsedWidth: 56 },
          Table: { headerBg: isDark ? '#202631' : '#f2f4f7' },
        },
      }}
    >
      <AntdApp>
        <BrowserRouter>
          {/* 向导系统:需要 router + antd 上下文,置于 Suspense 外对全局生效 */}
          <GuideProvider>
            <Suspense fallback={fallback}>
              <AppRoutes />
            </Suspense>
          </GuideProvider>
        </BrowserRouter>
      </AntdApp>
    </ConfigProvider>
  )
}
