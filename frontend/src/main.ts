import { createApp } from 'vue'
import '@fontsource-variable/geist'
import './style.css'
import Claim from './Claim.vue'

async function mount() {
  const admin = /^\/admin(?:\/|$)/.test(location.pathname)
  if (admin) document.title = '赛事管理后台'
  const app = createApp(admin ? (await import('./Admin.vue')).default : Claim)
  app.mount('#app')
  // 清空浏览器后退缓存中的表单、领取结果和管理会话视图。
  window.addEventListener('pagehide', () => app.unmount(), { once: true })
  window.addEventListener('pageshow', event => {
    if (event.persisted) location.reload()
  })
}

void mount()
