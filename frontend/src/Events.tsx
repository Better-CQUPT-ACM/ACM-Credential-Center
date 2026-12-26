import { useState, useEffect } from 'react'
import { ArrowUpRight, CalendarDays, RefreshCw, Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import type { AdminApi } from './api'
import { dateText, windowStatus, type Contest } from './roster'
import { Feedback, Status, useTask } from './shared'
import EventDetail from './EventDetail'
import { EventForm } from './EventForm'

export default function Events({ api, templates }: { api: AdminApi; templates: () => void }) {
  const [active, setActive] = useState<Contest>()
  const [items, setItems] = useState<Contest[]>([])
  const [now, setNow] = useState(Date.now)
  const [creating, setCreating] = useState(false)
  const { busy, error, run } = useTask()
  function overview() {
    setActive(undefined)
    setCreating(false)
    void run(async () => {
      setItems(await api<Contest[]>('/events'))
      setNow(Date.now())
    })
  }
  useEffect(() => {
    overview()
    const timer = setInterval(() => setNow(Date.now()), 30000)
    return () => clearInterval(timer)
  }, [api])
  if (active)
    return (
      <EventDetail
        api={api}
        contest={active}
        templates={templates}
        back={overview}
        updated={(details) => setActive({ ...active, ...details })}
      />
    )
  return (
    <>
      <div className="row spread">
        <h1>赛事与选手</h1>
        <div className="row">
          <Button variant="outline" size="icon" disabled={busy} aria-label="刷新赛事" onClick={overview}>
            <RefreshCw />
          </Button>
          <Button disabled={busy} onClick={() => setCreating(true)}>
            <Plus />
            新建赛事
          </Button>
        </div>
      </div>
      <Feedback error={error} />
      {!items.length ? (
        <Card className="empty items-center gap-3">
          <CalendarDays className="size-9" />
          <h2>{busy ? '正在加载赛事…' : '暂无赛事'}</h2>
        </Card>
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {items.map((c) => {
            const status = windowStatus(c, now)
            return (
              <button
                className="stack group rounded-xl border bg-card p-5 text-left shadow-xs transition hover:border-ring hover:shadow-sm"
                disabled={busy}
                key={c.id}
                onClick={() => setActive(c)}
              >
                <span className="row spread">
                  <Status good={status === '领取中'}>{status}</Status>
                  <ArrowUpRight className="muted group-hover:text-foreground" />
                </span>
                <strong className="break-all text-xl font-semibold">{c.name}</strong>
                <span className="flex items-start gap-2 text-xs muted">
                  <CalendarDays />
                  {dateText(c.startsAt)} 至 {dateText(c.endsAt)}
                </span>
                <span className="row spread mt-auto">
                  <span>共 {c.total} 人</span>
                  <span>已领取 {c.claimed} 人</span>
                </span>
                <Progress value={(100 * c.claimed) / (c.total || 1)} aria-label="领取进度" />
              </button>
            )
          })}
        </div>
      )}
      {creating && <EventForm api={api} close={() => setCreating(false)} saved={overview} />}
    </>
  )
}
