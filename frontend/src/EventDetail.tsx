import { useEffect, useState } from 'react'
import { ArrowLeft, Pencil, RefreshCw, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card } from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import { explain, RequestError, type AdminApi } from './api'
import {
  listRequest,
  mailCounts,
  mailFilters,
  mailKinds,
  mailPath,
  mailSubmission,
  retainMailSelection,
  saveInterval,
  validInterval,
  type ListKind,
  type MailPlan,
  type MailReport,
  type MailState,
  type QueueAction,
} from './mail'
import {
  dateText,
  download,
  emptyFilters,
  filterRoster,
  listNames,
  summary,
  unclaimedCsv,
  type Contest,
  type ContestDetails,
} from './roster'
import { rosterRequests, useRoster } from './useRoster'
import { Actions, Feedback, keys, Modal, useTask } from './shared'
import { EventForm } from './EventForm'
import RosterToolbar, { type Panel } from './RosterToolbar'
import Enrollment from './Enrollment'
import CopyParticipants from './CopyParticipants'
import CredentialGenerator from './CredentialGenerator'
import { CredentialExport, RosterAction } from './RosterAction'
import MailQueue from './MailQueue'
import MailComposer from './MailComposer'

const tabs = { roster: '选手名单', ...mailKinds }
type Tab = keyof typeof tabs
type Props = {
  contest: Contest
  api: AdminApi
  templates: () => void
  back: () => void
  updated: (details: ContestDetails) => void
}

export default function EventDetail({ contest, api, templates, back, updated }: Props) {
  const endpoint = '/events/' + contest.id
  const [tab, setTab] = useState<Tab>('roster')
  const [revision, reload] = useState(0)
  const [loading, setLoading] = useState(true)
  const [panel, setPanel] = useState<Panel>()
  const [notice, setNotice] = useState('')
  const [confirmation, setConfirmation] = useState('')
  const [interval, setIntervalSeconds] = useState(contest.mailIntervalSeconds ?? 3)
  const [draft, setDraft] = useState<string>()
  const seconds = Number(draft ?? interval)
  const { busy: writing, run, error, setError } = useTask()
  const busy = loading || writing
  const r = useRoster()
  const { mail, rows, members, chosen, setRows, setMail, setSelected, filters, setFilters } = r
  const stats = summary(rows)
  const list = tab === 'promotion' || tab === 'award' ? tab : undefined
  const counts = mail ? mailCounts(mail, members) : {}
  const showSending = mail?.enabled && (!list || members.length > 0)
  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    Promise.allSettled(rosterRequests(api, contest.id, tab, signal)).then(([people, report]) => {
      if (signal.aborted) return
      const state = report.status === 'fulfilled' ? report.value : undefined
      setRows(people.status === 'fulfilled' ? people.value : [])
      setMail(state)
      if (!state?.showDelivery) setFilters((f) => ({ ...f, mail: '' }))
      if (validInterval(state?.mailIntervalSeconds)) setIntervalSeconds(state.mailIntervalSeconds)
      if (people.status === 'rejected') setError(explain(people.reason))
      setLoading(false)
    })
    return () => controller.abort()
  }, [api, contest.id, tab, revision, setRows, setMail, setFilters, setError])
  function close() {
    setPanel(undefined)
    setError('')
  }
  function refresh(message = '', failure = '', next: Tab = tab) {
    setPanel(undefined)
    setError(failure)
    setNotice(message)
    setLoading(true)
    setDraft(undefined)
    if (next !== tab) {
      r.filter(emptyFilters())
      setMail(undefined)
      setTab(next)
    } else setSelected(new Set())
    reload((n) => n + 1)
  }
  const common = { api, contest, close, complete: refresh }
  function imported(message: string) {
    r.setPage(0)
    setFilters(emptyFilters())
    refresh(message)
  }
  function sync(previous: MailState, next: MailState) {
    if (mail !== previous || busy || tab !== next.kind) return
    setMail(next)
    if (r.selected.size) {
      const visible = filterRoster(
        rows.filter((row) => next.kind === 'claim' || next.rows.has(row.id)),
        filters,
        next,
      )
      setSelected(retainMailSelection(previous, next, visible, r.selected))
    }
    if (validInterval(next.mailIntervalSeconds)) {
      if (seconds === interval) setDraft(undefined)
      setIntervalSeconds(next.mailIntervalSeconds)
    }
  }
  function updateInterval() {
    if (!validInterval(seconds) || seconds === interval) return
    setNotice('')
    void run(
      async () => {
        setIntervalSeconds(await saveInterval(api, contest.id, seconds))
        setDraft(undefined)
        setNotice('发送间隔已保存。')
      },
      (e) => (e instanceof RequestError ? e.message : '无法确认保存结果，请重新进入赛事核对。'),
    )
  }
  function add(kind: ListKind) {
    setNotice('')
    void run(async () => {
      const report = await api<MailReport>(mailPath(contest.id, kind))
      const existing = new Set(report.rows.map((row) => row.id))
      const people = chosen.filter((row) => !existing.has(row.id))
      if (!people.length) return setNotice('所选选手均已在' + listNames[kind] + '中。')
      prepare(listRequest(kind, people, 'add'))
    })
  }
  function prepare(plan?: MailPlan) {
    if (!plan) return
    setError('')
    if (plan.action === 'refresh') submitMail(plan)
    else setPanel({ type: 'mail', plan })
  }
  function submitMail(plan: MailPlan) {
    const body = mailSubmission(plan)
    if (!body) return
    const { kind, action } = plan
    void run(
      async () => {
        const result = await api<{ count: number }>(mailPath(contest.id, kind, action), body)
        if (result?.count !== plan.body.ids.length) throw new Error()
        const { count } = result
        if (action === 'add' && kind !== 'claim')
          return refresh(count + ' 人已加入' + listNames[kind] + '，本次未发送邮件。', '', kind)
        refresh(
          action === 'edit'
            ? '名单已更新，未发送邮件。'
            : action === 'remove'
              ? count + ' 人已移出名单。'
              : action === 'refresh'
                ? '已提交投递查询。'
                : count + ' 封邮件已加入发送队列。',
        )
      },
      (e) => {
        const message = e instanceof RequestError && e.status < 500 ? e.message : '提交结果未知，请刷新后核对。'
        if (action !== 'add' && action !== 'edit') refresh('', message)
        return message
      },
    )
  }
  function control(action: QueueAction, body: { queueId: number }) {
    void run(
      async () => {
        await api(endpoint + '/mail/' + action, body)
        refresh({ pause: '已暂停发送。', resume: '已继续发送。', cancel: '已取消排队中的邮件。' }[action])
      },
      (e) => {
        const message = e instanceof RequestError ? e.message : '无法确认操作结果，请核对队列状态。'
        refresh('', message)
        return message
      },
    )
  }
  function unclaimed() {
    setNotice('')
    setError('')
    try {
      download(
        new Blob([unclaimedCsv(r.visible)], { type: 'text/csv;charset=utf-8' }),
        'unclaimed-' + contest.id + '.csv',
      )
    } catch (e) {
      setError(e instanceof Error ? e.message : '下载失败，请检查浏览器设置。')
    }
  }
  return (
    <>
      <div className="row spread">
        <Button variant="ghost" onClick={back}>
          <ArrowLeft />
          全部赛事
        </Button>
        <div className="row">
          <Button variant="outline" disabled={busy} onClick={() => refresh()}>
            <RefreshCw />
            {tab === 'roster' ? '刷新名单' : '刷新状态'}
          </Button>
          {tab === 'roster' && (
            <Button
              variant="ghost"
              className="error"
              disabled={busy}
              onClick={() => {
                setConfirmation('')
                setError('')
                setPanel({ type: 'delete' })
              }}
            >
              <Trash2 />
              删除赛事
            </Button>
          )}
        </div>
      </div>
      <Card className="panel">
        <div className="row spread">
          <h1>{contest.name}</h1>
          <Button variant="outline" disabled={busy} onClick={() => setPanel({ type: 'edit' })}>
            <Pencil />
            编辑赛事
          </Button>
        </div>
        <p className="muted">
          {dateText(contest.startsAt)} 至 {dateText(contest.endsAt)}
          {contest.eventGroup && '　赛事群 ' + contest.eventGroup}
        </p>
        <nav className="row gap-1 border-b pb-3" aria-label="赛事详情">
          {keys(tabs).map((key) => (
            <Button
              className="max-sm:px-2"
              size="sm"
              variant={key === tab ? 'default' : 'ghost'}
              aria-pressed={key === tab}
              key={key}
              disabled={busy}
              onClick={() => {
                if (tab !== key) refresh('', '', key)
              }}
            >
              {tabs[key]}
            </Button>
          ))}
        </nav>
        {tab === 'roster' ? (
          <>
            <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
              {Object.entries({
                参赛选手: stats.total,
                已领取: stats.claimed,
                未领取: stats.remaining,
                领取率: stats.rate,
              }).map(([label, value]) => (
                <div key={label}>
                  <span className="muted">{label}</span>
                  <b className="mt-1 block text-2xl font-semibold tabular-nums">{value}</b>
                </div>
              ))}
            </div>
            <Progress aria-label="领取进度" value={(100 * stats.claimed) / (stats.total || 1)} />
          </>
        ) : mail ? (
          <>
            {!mail.enabled && (
              <div className="row spread note">
                <p>
                  {mail.templateId
                    ? '发信配置不可用，请检查腾讯云 SES 凭据和发信地址。'
                    : mailKinds[mail.kind] + '尚未填写模板 ID。'}
                  {list && '可先整理名单。'}
                </p>
                <Button variant="outline" onClick={templates}>
                  去模板管理
                </Button>
              </div>
            )}
            {showSending && (
              <>
                <form
                  className="row"
                  onSubmit={(e) => {
                    e.preventDefault()
                    updateInterval()
                  }}
                >
                  <label className="row">
                    本场共用发送间隔
                    <Input
                      className="w-24"
                      aria-label="发送间隔"
                      type="number"
                      inputMode="numeric"
                      value={draft ?? interval}
                      min={1}
                      max={3600}
                      required
                      disabled={busy}
                      onChange={(e) => {
                        setDraft(e.target.value)
                        setNotice('')
                      }}
                    />
                    秒/封
                  </label>
                  <Button variant="outline" disabled={busy || !validInterval(seconds) || seconds === interval}>
                    保存间隔
                  </Button>
                  {!validInterval(seconds) ? (
                    <small className="error">请输入 1 至 3600 的整数</small>
                  ) : (
                    seconds !== interval && <small>当前 {interval} 秒/封</small>
                  )}
                </form>
                <div className="row" role="group" aria-label="筛选邮件状态">
                  <Button
                    size="sm"
                    variant={!filters.mail ? 'default' : 'outline'}
                    onClick={() => r.filter({ mail: '' })}
                  >
                    全部 {members.length}
                  </Button>
                  {keys(mailFilters)
                    .filter((k) => k in counts || filters.mail === k)
                    .map((k) => (
                      <Button
                        size="sm"
                        variant={filters.mail === k ? 'default' : 'outline'}
                        key={k}
                        onClick={() => r.filter({ mail: k })}
                      >
                        {mailFilters[k]} {counts[k] ?? 0}
                      </Button>
                    ))}
                </div>
              </>
            )}
            {(showSending || !!counts.queued) && (
              <MailQueue api={api} contest={contest} mail={mail} busy={busy} sync={sync} control={control} />
            )}
          </>
        ) : (
          !busy && (
            <p className="error" role="alert">
              邮件状态加载失败，请刷新状态。
            </p>
          )
        )}
      </Card>
      <Feedback error={panel ? '' : error} notice={notice} />
      {loading ? (
        <p className="muted" role="status">
          正在更新…
        </p>
      ) : mail && list && !members.length && !error ? (
        <Card className="empty items-center">
          <h2>{listNames[list]}为空</h2>
          <p>在选手名单中勾选选手，点击「加入名单」。</p>
          <Button onClick={() => refresh('', '', 'roster')}>去选择选手</Button>
        </Card>
      ) : (
        (tab === 'roster' || (list ? mail && members.length > 0 : mail?.enabled)) && (
          <Card className="panel min-w-0">
            <RosterToolbar
              roster={r}
              busy={busy}
              open={setPanel}
              prepare={prepare}
              add={add}
              unclaimed={unclaimed}
              back={() => refresh('', '', 'roster')}
            />
          </Card>
        )
      )}
      {(panel?.type === 'file' || panel?.type === 'single') && (
        <Enrollment {...common} mode={panel.type} person={panel.person} complete={imported} />
      )}
      {(panel?.type === 'copy' || panel?.type === 'import') && (
        <CopyParticipants
          {...common}
          people={panel.type === 'copy' ? chosen : undefined}
          mail={mail}
          complete={
            panel.type === 'import'
              ? imported
              : (message) => {
                  close()
                  setSelected(new Set())
                  setNotice(message)
                }
          }
        />
      )}
      {panel?.type === 'export' && (
        <CredentialExport
          {...common}
          rows={rows}
          people={chosen}
          complete={(message) => {
            close()
            setNotice(message)
          }}
        />
      )}
      {panel?.type === 'operation' &&
        (panel.mode === 'generate' ? (
          <CredentialGenerator {...common} people={panel.people} />
        ) : (
          <RosterAction {...common} mode={panel.mode} people={panel.people} />
        ))}
      {panel?.type === 'mail' && (
        <MailComposer
          initial={panel.plan}
          contest={contest.name}
          busy={busy}
          selected={chosen.length}
          error={error}
          close={close}
          confirm={submitMail}
        />
      )}
      {panel?.type === 'edit' && (
        <EventForm
          contest={contest}
          api={api}
          close={close}
          saved={(details) => {
            updated(details)
            if (details.startsAt !== contest.startsAt || details.endsAt !== contest.endsAt) refresh('赛事信息已保存。')
            else {
              close()
              setNotice('赛事信息已保存。')
            }
          }}
        />
      )}
      {panel?.type === 'delete' && (
        <Modal title="删除整场赛事" busy={busy} close={close}>
          <p className="error">
            将永久删除此赛事及全部选手、比赛凭据和兑换码。操作无法恢复，也无法收回已领取的账号和密码。
          </p>
          <label className="field">
            请输入完整赛事名「{contest.name}」确认
            <Input
              autoComplete="off"
              disabled={busy}
              value={confirmation}
              onChange={(e) => setConfirmation(e.target.value)}
            />
          </label>
          <Feedback error={error} />
          <Actions
            danger
            close={close}
            busy={busy}
            disabled={confirmation !== contest.name}
            onConfirm={() =>
              void run(async () => {
                await api(endpoint + '/delete-event', { name: confirmation })
                back()
              })
            }
          >
            永久删除赛事
          </Actions>
        </Modal>
      )}
    </>
  )
}
