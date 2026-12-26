import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { explain, RequestError } from './api'
import { type ListKind, type MailState } from './mail'
import {
  contestDraft,
  copySelection,
  emptyFilters,
  listNames,
  rosterBatchLimit,
  windowStatus,
  type Contest,
  type Participant,
} from './roster'
import { rosterRequests, useRoster } from './useRoster'
import { EventFields, eventBody } from './EventForm'
import { RosterTable, RosterFilters } from './RosterTable'
import { keys, Modal, Actions, Feedback, useTask, type PanelProps } from './shared'

const sources = { roster: '选手名单', ...listNames }

export default function CopyParticipants({
  contest,
  api,
  people,
  mail,
  close,
  complete,
}: PanelProps & { people?: Participant[]; mail?: MailState }) {
  const [outgoing] = useState(() => people && copySelection(people, mail))
  const [others, setOthers] = useState<Contest[]>([])
  const [id, setId] = useState<number>()
  const [kind, setKind] = useState<'roster' | ListKind>('roster')
  const [loading, setLoading] = useState(true)
  const { busy, error, setError, run } = useTask()
  const [draft, change] = useState(() => {
    const draft = contestDraft()
    if (outgoing && mail?.kind === 'promotion') {
      const names = new Set(outgoing.ids.map((id) => mail.rows.get(id)?.detail))
      if (names.size === 1) draft.name = [...names][0] ?? ''
    }
    return draft
  })
  const roster = useRoster()
  const { setRows, setMail } = roster
  const count = outgoing?.ids.length ?? roster.chosen.length
  const closed = (e: Contest) => windowStatus(e, Date.now()) === '已截止'
  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    api<Contest[]>('/events', undefined, undefined, signal)
      .then((data) => {
        if (signal.aborted) return
        const events = data.filter((e) => e.id !== contest.id)
        setOthers(events)
        if (outgoing && events.every(closed)) setId(0)
      })
      .catch((e) => {
        if (!signal.aborted) setError(explain(e))
      })
      .finally(() => {
        if (!signal.aborted) setLoading(false)
      })
    return () => controller.abort()
  }, [api, contest.id, outgoing, setError])
  useEffect(() => {
    if (outgoing || !id) return
    const controller = new AbortController()
    const { signal } = controller
    setLoading(true)
    setError('')
    setRows([])
    setMail(undefined)
    Promise.all(rosterRequests(api, id, kind, signal))
      .then(([rows, state]) => {
        if (signal.aborted) return
        setRows(rows)
        setMail(state)
      })
      .catch((e) => {
        if (!signal.aborted) setError(explain(e))
      })
      .finally(() => {
        if (!signal.aborted) setLoading(false)
      })
    return () => controller.abort()
  }, [id, kind, outgoing, api, setRows, setMail, setError])
  const ready = !loading && id !== undefined && count > 0 && count <= rosterBatchLimit
  function submit() {
    if (!ready) return
    const target = outgoing ? others.find((e) => e.id === id) : contest
    const newEvent = id === 0 ? eventBody(draft) : undefined
    if (!target && !newEvent) return setError('请填写赛事名称，并确保截止时间晚于开始时间。')
    const selection = outgoing ?? copySelection(roster.chosen, roster.mail)
    void run(
      async () => {
        const result = await api<{ targetEventId: number; copied: number; skipped: number }>(
          '/events/' + (outgoing ? contest.id : id) + '/participants/copy',
          { ...selection, targetEventId: target?.id, newEvent },
        )
        if (result.copied + result.skipped !== count || (target && result.targetEventId !== target.id))
          throw new Error()
        complete(
          `已向「${target?.name ?? draft.name}」导入 ${result.copied} 人，跳过 ${result.skipped} 名学号重复的选手。`,
        )
      },
      (e) => (e instanceof RequestError ? e.message : '提交结果未知，请先刷新赛事并核对目标名单。'),
    )
  }
  return (
    <Modal
      title={outgoing ? '复制到其他比赛' : '从其他比赛导入'}
      busy={busy}
      close={close}
      className={outgoing ? '' : 'sm:max-w-5xl'}
    >
      <p>
        {outgoing ? '来源' : '导入到'}「{contest.name}」
      </p>
      <label className="field">
        {outgoing ? '目标比赛' : '来源比赛'}
        <select
          value={id ?? ''}
          disabled={busy}
          onChange={(e) => {
            roster.filter(emptyFilters())
            setId(Number(e.target.value))
          }}
        >
          <option value="" disabled>
            {!outgoing && !loading && !others.length ? '暂无其他比赛' : '请选择比赛'}
          </option>
          {outgoing && <option value="0">新建赛事并复制</option>}
          {others.map((e) => (
            <option key={e.id} value={e.id} disabled={!!outgoing && closed(e)}>
              {e.name}（#{e.id}，{outgoing && closed(e) ? '领取已截止' : e.total + ' 人'}）
            </option>
          ))}
        </select>
      </label>
      {id === 0 && <EventFields draft={draft} change={change} busy={busy} />}
      {!outgoing && !!id && (
        <>
          <div className="row">
            {keys(sources).map((key) => (
              <Button
                key={key}
                disabled={busy}
                aria-pressed={key === kind}
                variant={key === kind ? 'default' : 'outline'}
                onClick={() => {
                  if (key === kind) return
                  roster.filter(emptyFilters())
                  setKind(key)
                }}
              >
                {sources[key]}
              </Button>
            ))}
          </div>
          {!loading && (
            <>
              <RosterFilters roster={roster} busy={busy} />
              <div className="max-h-[40dvh] overflow-auto">
                <RosterTable roster={roster} busy={busy} />
              </div>
            </>
          )}
        </>
      )}
      {loading && <p>正在读取…</p>}
      <p className="note">
        只复制报名资料，跳过同场重复学号。账号、密码、兑换码和领取记录均不复制。每次最多 {rosterBatchLimit} 人。
      </p>
      <Feedback error={error} />
      <Actions busy={busy} close={close} disabled={!ready} onConfirm={submit}>
        确认{outgoing ? '复制' : '导入'} {count} 人
      </Actions>
    </Modal>
  )
}
