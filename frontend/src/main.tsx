import { createRoot } from 'react-dom/client'
import '@fontsource-variable/geist'
import './style.css'

async function mount() {
  const root = createRoot(document.getElementById('app')!)
  if (location.pathname === '/admin') {
    document.title = '赛事管理后台'
    const { default: Admin } = await import('./Admin')
    root.render(<Admin />)
  } else {
    const { default: Claim } = await import('./Claim')
    root.render(<Claim />)
  }
  // 不把领取结果或管理会话留在浏览器的后退缓存里。
  window.addEventListener('pagehide', () => root.unmount(), { once: true })
  window.addEventListener('pageshow', (e) => {
    if (e.persisted) location.reload()
  })
}

void mount()
