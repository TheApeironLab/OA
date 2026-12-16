import { useRef, useState, useSyncExternalStore, type PointerEvent, type ReactNode } from 'react'
import { create } from 'zustand'
import { Drawer, type DrawerProps } from 'antd'
import { DrawerForm, type DrawerFormProps } from '@ant-design/pro-components'
import './resizable-drawer.css'

interface IDrawerSize {
  drawerKey: string
  width: number
}

function subscribeViewport(onChange: () => void) {
  window.addEventListener('resize', onChange)
  return () => window.removeEventListener('resize', onChange)
}

const useDrawerWidths = create<Record<string, number>>(() => ({}))

function useDrawerSize(drawerKey: string, defaultWidth: number) {
  const storageKey = `qzt:drawer-width:${drawerKey}`
  const [initialWidth] = useState(() => {
    try {
      const saved = Number(localStorage.getItem(storageKey))
      if (Number.isFinite(saved) && saved > 0) {
        return saved
      }
    } catch {
      // 隐私模式下仍可在当前页面调整。
    }
    return defaultWidth
  })
  const preferred = useDrawerWidths(state => state[storageKey] ?? initialWidth)
  const viewport = useSyncExternalStore(subscribeViewport, () => window.innerWidth)
  const isMobile = viewport <= 576
  const maxWidth = Math.floor(viewport * 0.9)
  const minWidth = Math.min(defaultWidth, 480)
  const clamp = (value: number) => Math.min(maxWidth, Math.max(minWidth, Math.round(value)))
  const [dragWidth, setDragWidth] = useState<number | null>(null)
  const width = isMobile ? viewport : clamp(dragWidth ?? preferred)
  const drag = useRef<{ pointerId: number; x: number; width: number } | null>(null)

  function saveWidth(value: number) {
    useDrawerWidths.setState({ [storageKey]: value })
    try {
      if (value === defaultWidth) {
        localStorage.removeItem(storageKey)
      } else {
        localStorage.setItem(storageKey, String(value))
      }
    } catch {
      // 浏览器可能禁用本地存储。
    }
  }

  function onPointerDown(event: PointerEvent<HTMLDivElement>) {
    if (event.button !== 0 || !event.isPrimary) {
      return
    }
    event.currentTarget.setPointerCapture(event.pointerId)
    drag.current = { pointerId: event.pointerId, x: event.clientX, width }
  }

  function onPointerMove(event: PointerEvent<HTMLDivElement>) {
    const start = drag.current
    if (start?.pointerId === event.pointerId) {
      setDragWidth(clamp(start.width + start.x - event.clientX))
    }
  }

  function onPointerUp(event: PointerEvent<HTMLDivElement>) {
    const start = drag.current
    if (start?.pointerId === event.pointerId) {
      const nextWidth = clamp(start.width + start.x - event.clientX)
      if (nextWidth !== start.width) {
        saveWidth(nextWidth)
      }
      onDragEnd()
    }
  }

  function onDragEnd() {
    drag.current = null
    setDragWidth(null)
  }

  function drawerRender(panel: ReactNode) {
    return (
      <>
        {panel}
        {!isMobile && (
          <div
            className="qzt-drawer-resizer"
            role="separator"
            aria-label="调整抽屉宽度"
            aria-orientation="vertical"
            aria-valuemin={minWidth}
            aria-valuemax={maxWidth}
            aria-valuenow={width}
            tabIndex={0}
            title="左右拖动调整宽度，双击恢复默认宽度"
            onPointerDown={onPointerDown}
            onPointerMove={onPointerMove}
            onPointerUp={onPointerUp}
            onLostPointerCapture={onDragEnd}
            onDoubleClick={() => saveWidth(defaultWidth)}
            onKeyDown={(event) => {
              if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
                event.preventDefault()
                saveWidth(clamp(width + (event.key === 'ArrowLeft' ? 16 : -16)))
              } else if (event.key === 'Home') {
                event.preventDefault()
                saveWidth(defaultWidth)
              }
            }}
          />
        )}
      </>
    )
  }

  return { width, drawerRender, classNames: { wrapper: 'qzt-resizable-wrapper' } }
}

export default function ResizableDrawer({ drawerKey, width, ...props }: IDrawerSize & DrawerProps) {
  const size = useDrawerSize(drawerKey, width)
  return <Drawer {...props} {...size} />
}

export function ApprovalDetailDrawer(props: Omit<DrawerProps, 'width'>) {
  return <ResizableDrawer {...props} drawerKey="oa/approval-detail" width={980} />
}

export function ResizableDrawerForm<T>({ drawerKey, width, drawerProps, ...props }: IDrawerSize & DrawerFormProps<T>) {
  const size = useDrawerSize(drawerKey, width)
  return <DrawerForm<T> {...props} drawerProps={{ ...drawerProps, ...size }} />
}
