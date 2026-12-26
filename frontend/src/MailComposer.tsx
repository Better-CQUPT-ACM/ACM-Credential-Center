import { useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import {
  awardBatch,
  awardSummary,
  invalidMailDetail,
  mailKinds,
  mailSubmission,
  validMailDetail,
  type MailPlan,
} from './mail'
import { Actions, Modal, Feedback, Status } from './shared'

const buttons = {
  add: '确认加入',
  edit: '保存修改',
  remove: '确认移出',
  send: '确认发送',
  resend: '确认补发',
  refresh: '查询投递',
}
type Props = {
  initial: MailPlan
  contest: string
  selected: number
  busy: boolean
  error: string
  close: () => void
  confirm: (plan: MailPlan) => void
}

export default function MailComposer({ initial, contest, selected, busy, error, close, confirm }: Props) {
  const [plan, change] = useState(initial)
  const { action, kind, recipients } = plan
  const writing = action === 'add' || action === 'edit'
  const promotion = kind === 'promotion'
  const list = promotion ? '晋级名单' : '获奖名单'
  const label = promotion ? '下一场赛事名称' : '奖项'
  const title = {
    add: '加入' + list,
    edit: '编辑' + label,
    remove: '移出' + list,
    send: '发送' + mailKinds[kind],
    resend: '补发' + mailKinds[kind],
    refresh: '查询投递',
  }[action]
  const [byStudent, setByStudent] = useState(false)
  const [draft, setDraft] = useState('')
  const entries = useRef<HTMLUListElement>(null)
  const preview = draft ? recipients.map((person) => ({ ...person })) : undefined
  const batch = preview && awardBatch(preview, draft, byStudent)
  const awards = kind === 'award' && action !== 'remove' ? awardSummary(recipients) : undefined
  const unchanged =
    action === 'edit' && (promotion ? plan.nextEventName : recipients[0].detail).trim() === initial.recipients[0].detail
  function apply() {
    if (!preview || !batch?.count) return
    batch.apply()
    change({ ...plan, recipients: preview })
    setDraft('')
  }
  return (
    <Modal title={title} busy={busy} close={close} className="sm:max-w-2xl">
      <div className="row spread">
        <b>{contest}</b>
        <Status>{recipients.length} 位选手</Status>
      </div>
      {writing && (
        <p className="note">
          {action === 'add' &&
            selected > recipients.length &&
            `已跳过名单内的 ${selected - recipients.length} 人，原有内容保留。`}
          保存名单不会发送邮件。请在「{mailKinds[kind]}」中核对后发送。
        </p>
      )}
      {action === 'remove' && (
        <p className="note">仅从本场{list}移出以下选手，保留报名资料和投递记录。已发邮件无法撤回。</p>
      )}
      {writing && promotion && (
        <label className="field">
          {label}
          <Input
            value={plan.nextEventName}
            disabled={busy}
            autoComplete="off"
            onChange={(e) => change({ ...plan, nextEventName: e.target.value })}
          />
          {plan.nextEventName && !validMailDetail(plan.nextEventName) && (
            <small className="error">{invalidMailDetail}</small>
          )}
        </label>
      )}
      {awards && recipients.length > 1 && (
        <>
          {action === 'add' && (
            <div className="stack gap-2">
              <div className="row spread">
                <b>{byStudent ? '按学号粘贴' : '统一填写奖项'}</b>
                <Button
                  variant="ghost"
                  disabled={busy}
                  onClick={() => (batch ? setDraft('') : setByStudent(!byStudent))}
                >
                  {batch ? '清空输入' : byStudent ? '统一填写奖项' : '按学号粘贴'}
                </Button>
              </div>
              <div className="row">
                {byStudent ? (
                  <Textarea
                    aria-label="粘贴学号和奖项"
                    rows={3}
                    disabled={busy}
                    placeholder="从表格复制学号和奖项两列，保留前导零和大小写"
                    value={draft}
                    onChange={(e) => setDraft(e.target.value)}
                  />
                ) : (
                  <Input
                    className="flex-1"
                    aria-label="统一填写奖项"
                    value={draft}
                    disabled={busy}
                    placeholder="例如 一等奖"
                    onChange={(e) => setDraft(e.target.value)}
                  />
                )}
                <Button variant="outline" disabled={busy || !batch?.count} onClick={apply}>
                  {byStudent ? '应用到匹配选手' : '应用到全部'}
                </Button>
              </div>
              {batch?.errors.length ? (
                <div role="alert" className="error max-h-28 overflow-auto">
                  {batch.errors.map((issue) => (
                    <p key={issue}>{issue}</p>
                  ))}
                </div>
              ) : batch ? (
                <small>
                  将填写 {batch.count} 人，覆盖其中 {batch.overwritten} 人已填的奖项。请先应用或清空输入。
                </small>
              ) : (
                <small className="muted">可在下方逐人填写或修改。</small>
              )}
            </div>
          )}
          <div className="row" role="status">
            奖项汇总
            {[...awards.counts].map(([award, count]) => (
              <Status key={award}>
                {award} {count} 人
              </Status>
            ))}
            {awards.first >= 0 && (
              <Button
                variant="ghost"
                className="error"
                disabled={busy}
                onClick={() => entries.current?.children[awards.first]?.querySelector('input')?.focus()}
              >
                漏填 {awards.missing} 人，格式有误 {awards.invalid} 人 · 定位
              </Button>
            )}
          </div>
        </>
      )}
      <ul ref={entries} className="max-h-[38dvh] divide-y overflow-auto">
        {recipients.map((person, i) => (
          <li key={person.id} className="row spread p-2">
            <div>
              <p>
                {person.name}　{person.studentId}
              </p>
              <p className="muted">{person.email}</p>
            </div>
            {writing && !promotion ? (
              <div className="w-56">
                <Input
                  aria-label={'奖项 ' + person.name + ' ' + (person.studentId || person.email)}
                  value={person.detail}
                  disabled={busy}
                  autoComplete="off"
                  placeholder="填写奖项名称"
                  onChange={(e) => {
                    const next = recipients.slice()
                    next[i] = { ...person, detail: e.target.value }
                    change({ ...plan, recipients: next })
                  }}
                />
                {person.detail && !validMailDetail(person.detail) && (
                  <small className="error">{invalidMailDetail}</small>
                )}
              </div>
            ) : (
              !writing &&
              kind !== 'claim' && (
                <div>
                  <p>
                    {label}　{person.detail}
                  </p>
                  {person.sentDetail && <p className="muted">上次投递「{person.sentDetail}」</p>}
                </div>
              )
            )}
          </li>
        ))}
      </ul>
      {action === 'resend' && (
        <>
          <p className="error">{kind === 'claim' && '补发使用原兑换码。'}收件人可能重复收到邮件。</p>
          <label className="row">
            <Checkbox
              checked={plan.reviewed}
              disabled={busy}
              onCheckedChange={(v) => change({ ...plan, reviewed: v === true })}
            />
            已核对收件人和内容，确认补发
          </label>
        </>
      )}
      <Feedback error={error} />
      <Actions
        busy={busy}
        close={close}
        danger={action === 'remove'}
        disabled={!!batch || unchanged || !mailSubmission(plan)}
        onConfirm={() => confirm(plan)}
      >
        {buttons[action]}
      </Actions>
    </Modal>
  )
}
