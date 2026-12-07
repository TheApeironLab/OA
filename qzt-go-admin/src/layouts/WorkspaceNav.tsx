import { Menu, type MenuProps } from 'antd'
import { HomeOutlined } from '@ant-design/icons'
import { useMemo, useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import MenuIcon from '../components/MenuIcon'
import type { SysMenu } from '../types'
import { visibleMenus, type MenuChain } from '../utils/menu'

interface Props {
  modules: SysMenu[]
  chain: MenuChain | null
  isHome: boolean
  collapsed: boolean
  siteName: string
  logoUrl?: string
  account: ReactNode
  onNavigate: () => void
}

type MenuItem = NonNullable<NonNullable<MenuProps['items']>[number]>

function moduleRank(module: SysMenu): number {
  if (module.path === '/approval') return 0
  if (module.path === '/oa') return 1
  return 2
}

function toItem(menu: SysMenu, depth = 0): MenuItem | null {
  if (menu.type === 1 && menu.path) {
    return {
      key: menu.path,
      icon: depth === 0 || menu.icon ? <MenuIcon icon={menu.icon} /> : undefined,
      label: <Link to={menu.path}>{menu.name}</Link>,
      title: menu.name,
    }
  }
  const children = visibleMenus(menu.children).flatMap((child) => toItem(child, depth + 1) ?? [])
  if (children.length === 0) return null
  return {
    key: String(menu.id),
    icon: depth === 0 || menu.icon ? <MenuIcon icon={menu.icon} /> : undefined,
    label: menu.name,
    children,
  }
}

export default function WorkspaceNav({ modules, chain, isHome, collapsed, siteName, logoUrl, account, onNavigate }: Props) {
  const navigate = useNavigate()
  const moduleKey = chain?.module.type === 0 ? String(chain.module.id) : undefined
  const groupKey = chain?.group ? String(chain.group.id) : undefined
  const activeKeys = [moduleKey, groupKey].filter((key) => key !== undefined)
  const activeBranch = activeKeys.join('/')
  const [nav, setNav] = useState({ activeBranch, openKeys: activeKeys })
  if (nav.activeBranch !== activeBranch) {
    setNav({ activeBranch, openKeys: [...new Set([...nav.openKeys, ...activeKeys])] })
  }

  const items = useMemo<NonNullable<MenuProps['items']>>(() => [
    { key: '/dashboard', icon: <HomeOutlined />, label: <Link to="/dashboard">工作台</Link>, title: '工作台' },
    ...[...modules]
      .sort((a, b) => moduleRank(a) - moduleRank(b))
      .flatMap((module) => toItem(module) ?? []),
  ], [modules])

  return (
    <div className="qzt-nav-inner">
      <Link to="/dashboard" className="qzt-brand" onClick={onNavigate} aria-label={siteName}>
        {logoUrl ? <img src={logoUrl} className="qzt-brand-logo" alt="" /> : <span className="qzt-brand-mark" aria-hidden="true">Q</span>}
        {!collapsed && <span className="qzt-brand-title">{siteName}</span>}
      </Link>
      <nav className="qzt-nav-scroll" aria-label="主导航" data-guide="global:module-nav">
        <Menu
          mode="inline"
          inlineCollapsed={collapsed}
          inlineIndent={16}
          items={items}
          selectedKeys={isHome ? ['/dashboard'] : chain?.leaf.path ? [chain.leaf.path] : []}
          openKeys={collapsed ? undefined : nav.openKeys}
          onOpenChange={collapsed ? undefined : (openKeys) => setNav({ activeBranch, openKeys })}
          onClick={({ key, domEvent }) => {
            if (domEvent.target instanceof Element && domEvent.target.closest('a')) {
              onNavigate()
              return
            }
            navigate(key)
            onNavigate()
          }}
        />
      </nav>
      <div className="qzt-nav-account">{account}</div>
    </div>
  )
}
