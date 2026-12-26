import { useCallback, useEffect, useRef, useState } from 'react'
import { CalendarDays, ClipboardList, LockKeyhole, LogOut, Mail } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/components/ui/tabs'
import {
  adminSession,
  loginError,
  request,
  RequestError,
  type AdminApi,
  type Credentials,
  type DownloadFormat,
} from './api'
import { Feedback, keys } from './shared'
import ThemeMenu from './ThemeMenu'
import Events from './Events'
import Audit from './Audit'
import MailTemplates from './MailTemplates'
import mark from './mark.svg'

const sections = {
  events: ['赛事与选手', CalendarDays],
  templates: ['模板管理', Mail],
  audit: ['审计日志', ClipboardList],
} as const

export default function Admin() {
  const [tab, setTab] = useState('events')
  const [checking, setChecking] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [session, setSession] = useState<Awaited<ReturnType<typeof adminSession>>>()
  const current = useRef(session)
  function lock(message = '会话已过期，请重新登录。') {
    current.current = undefined
    setSession(undefined)
    setError(message)
    setTab('events')
  }
  const api: AdminApi = useCallback(
    async <T,>(path: string, body?: object, format?: DownloadFormat, signal?: AbortSignal) => {
      const token = current.current
      if (!token || token !== session) throw new RequestError(401, '会话已切换，请重试。')
      try {
        const result = await request<T>('/admin' + path, body, token.csrf, format, signal)
        if (token !== current.current) throw new RequestError(401, '会话已切换，请重试。')
        return result
      } catch (e) {
        if (e instanceof RequestError && e.status === 401 && token === current.current) lock()
        throw e
      }
    },
    [session],
  )
  async function login(credentials?: Credentials) {
    setBusy(true)
    setError('')
    try {
      current.current = await adminSession(credentials)
      setSession(current.current)
    } catch (e) {
      if (credentials || !(e instanceof RequestError && e.status === 401)) setError(loginError(e))
    } finally {
      setChecking(false)
      setBusy(false)
    }
  }
  useEffect(() => {
    void login()
  }, [])
  useEffect(() => {
    if (!session) return
    const timer = window.setTimeout(() => lock(), session.remainingMs)
    return () => clearTimeout(timer)
  }, [session])
  async function logout() {
    setBusy(true)
    try {
      await api('/logout', {})
      lock('')
    } catch {
      if (current.current) setError('退出失败，会话可能仍然有效。请检查网络并重试。')
    } finally {
      setBusy(false)
    }
  }
  if (!session)
    return (
      <main className="grid min-h-svh place-items-center p-4">
        <div className="absolute right-6 top-6">
          <ThemeMenu />
        </div>
        {checking ? (
          <p className="muted" role="status">
            正在检查会话…
          </p>
        ) : (
          <Card className="w-full max-w-sm p-7">
            <div className="stack">
              <div className="grid size-11 place-items-center rounded-xl border bg-muted">
                <LockKeyhole className="size-5" />
              </div>
              <div>
                <p className="mb-1 text-xs font-semibold tracking-widest muted">CQUPT ACM</p>
                <h1>管理后台登录</h1>
              </div>
            </div>
            <form
              className="stack"
              method="post"
              onSubmit={(e) => {
                e.preventDefault()
                const form = e.currentTarget
                const pwd = form.elements.namedItem('password') as HTMLInputElement
                void login({
                  username: (form.elements.namedItem('username') as HTMLInputElement).value,
                  password: pwd.value,
                })
                pwd.value = ''
              }}
            >
              <Label className="field items-stretch">
                管理员账号
                <Input
                  name="username"
                  autoComplete="username"
                  autoCapitalize="none"
                  spellCheck={false}
                  readOnly={busy}
                  required
                />
              </Label>
              <Label className="field items-stretch">
                管理员密码
                <Input name="password" type="password" autoComplete="current-password" readOnly={busy} required />
              </Label>
              <Feedback error={error} />
              <Button disabled={busy}>{busy ? '登录中…' : '登录'}</Button>
            </form>
          </Card>
        )}
      </main>
    )
  return (
    <Tabs value={tab} onValueChange={setTab} className="gap-0">
      <header className="border-b bg-card">
        <div className="row mx-auto max-w-[1490px] gap-x-6 px-4 py-3 sm:px-7">
          <strong className="row text-base">
            <img src={mark} alt="" width="26" height="26" />
            ACM 赛事管理
          </strong>
          <TabsList aria-label="后台导航" className="order-last max-sm:w-full sm:order-none">
            {keys(sections).map((k) => {
              const [label, Icon] = sections[k]
              return (
                <TabsTrigger key={k} value={k}>
                  <Icon className="max-md:hidden" />
                  {label}
                </TabsTrigger>
              )
            })}
          </TabsList>
          <div className="row ml-auto">
            <ThemeMenu />
            <Button variant="ghost" onClick={logout} disabled={busy}>
              <LogOut />
              退出登录
            </Button>
          </div>
        </div>
      </header>
      <main className="stack mx-auto w-full max-w-[1490px] gap-5 px-4 py-6 sm:px-7 sm:py-8">
        <Feedback error={error} />
        <TabsContent value="events" className="stack data-[state=inactive]:hidden">
          <Events api={api} templates={() => setTab('templates')} />
        </TabsContent>
        <TabsContent value="templates">
          <MailTemplates api={api} />
        </TabsContent>
        <TabsContent value="audit">
          <Audit api={api} />
        </TabsContent>
      </main>
    </Tabs>
  )
}
