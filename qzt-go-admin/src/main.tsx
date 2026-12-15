import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import '@ant-design/v5-patch-for-react-19'
import 'antd/dist/reset.css'
import dayjs from 'dayjs'
import 'dayjs/locale/zh-cn'
import App from './App'

dayjs.locale('zh-cn')

const mount = () => createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)

if (window.parent !== window || window.location.pathname === '/auth/apeiron') {
  void import('./apeiron').then(({ connectApeiron }) => connectApeiron(mount)).catch(() => {
    document.getElementById('root')!.textContent = '无法建立 OA 会话，请从 Apeiron 重新打开应用。'
  })
} else {
  mount()
}
