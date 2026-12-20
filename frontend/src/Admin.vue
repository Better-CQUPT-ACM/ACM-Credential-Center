<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { LockKeyhole, LogOut } from '@lucide/vue'
import { adminSession, loginError, renewsSession, request, RequestError, type DownloadFormat } from './api'
import ThemeMenu from './ThemeMenu.vue'
import Events from './Events.vue'
import MailTemplates from './MailTemplates.vue'
import Audit from './Audit.vue'

const username = ref('')
const password = ref('')
const checking = ref(true)
const busy = ref(false)
const error = ref('')
const csrf = ref('')
const tabs = { events: '赛事与选手', templates: '模板管理', audit: '审计日志' }
const tab = ref<keyof typeof tabs>('events')
let idleTimer: number

function lock(message = '会话已过期，请重新登录。') {
  csrf.value = ''
  error.value = message
  tab.value = 'events'
  clearTimeout(idleTimer)
}

function refreshTimeout() {
  clearTimeout(idleTimer)
  idleTimer = window.setTimeout(lock, 15 * 60_000)
}

async function admin<T>(path: string, body?: object, format?: DownloadFormat, signal?: AbortSignal) {
  const current = csrf.value
  try {
    const data = await request<T>('/admin' + path, body, current, format, signal)
    if (current !== csrf.value) throw new RequestError(401, '会话已切换，请重试。')
    if (renewsSession(path)) refreshTimeout()
    return data
  } catch (e) {
    if (e instanceof RequestError && e.status === 401 && current === csrf.value) lock()
    throw e
  }
}

onUnmounted(() => clearTimeout(idleTimer))

async function session() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const credentials = checking.value ? undefined : { username: username.value, password: password.value }
    password.value = ''
    csrf.value = await adminSession(credentials)
    username.value = ''
    refreshTimeout()
  } catch (e) {
    if (!(checking.value && e instanceof RequestError && e.status === 401)) error.value = loginError(e)
  } finally {
    checking.value = false
    busy.value = false
  }
}
onMounted(session)

async function logout() {
  busy.value = true
  try {
    await admin('/logout', {})
    lock('')
  } catch {
    if (csrf.value) error.value = '退出失败，会话可能仍然有效。请检查网络并重试。'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main v-if="!csrf" class="gate">
    <ThemeMenu />
    <p v-if="checking" class="muted" role="status">正在检查会话…</p>
    <section v-else class="card auth-card">
      <div class="mark"><LockKeyhole /></div>
      <h1>管理后台登录</h1>
      <form class="stack" method="post" @submit.prevent="session">
        <label class="field">管理员账号
          <input v-model="username" autocomplete="username" autocapitalize="none" :spellcheck="false" required :readonly="busy" />
        </label>
        <label class="field">管理员密码
          <input v-model="password" type="password" autocomplete="current-password" required :readonly="busy" />
        </label>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <button class="primary" :disabled="busy">{{ busy ? '登录中…' : '登录' }}</button>
      </form>
    </section>
  </main>
  <template v-else>
    <header class="topbar">
      <strong>ACM 赛事管理</strong>
      <nav>
        <button v-for="(label, key) in tabs" :key="key" :class="tab === key ? 'primary' : 'ghost'" @click="tab = key">{{ label }}</button>
      </nav>
      <div class="row">
        <ThemeMenu />
        <button :disabled="busy" @click="logout"><LogOut />退出登录</button>
      </div>
    </header>
    <main class="dashboard stack">
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <Events v-if="tab === 'events'" :api="admin" @templates="tab = 'templates'" />
      <MailTemplates v-else-if="tab === 'templates'" :api="admin" />
      <Audit v-else :api="admin" />
    </main>
  </template>
</template>
