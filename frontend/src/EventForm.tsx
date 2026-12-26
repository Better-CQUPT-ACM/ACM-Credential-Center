import { useState } from 'react'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { type AdminApi } from './api'
import { Actions, Feedback, Modal, useTask } from './shared'
import { contestChanges, contestDraft, contestPayload, type Contest, type ContestDetails } from './roster'

type Draft = Required<ContestDetails>
export function EventFields({
  draft,
  change,
  busy,
  clearable,
}: {
  draft: Draft
  change: (value: Draft) => void
  busy: boolean
  clearable?: boolean
}) {
  function field(key: keyof Draft) {
    return {
      value: draft[key],
      onChange: (e: React.ChangeEvent<HTMLInputElement>) => change({ ...draft, [key]: e.target.value }),
    }
  }
  return (
    <fieldset className="stack" disabled={busy}>
      <label className="field">
        赛事名称
        <Input {...field('name')} required maxLength={100} />
      </label>
      <div className="field">
        <label htmlFor="event-group">赛事群（选填）</label>
        <div className="row">
          <Input
            id="event-group"
            className="flex-1"
            {...field('eventGroup')}
            maxLength={256}
            placeholder="群号或入群链接，领取成功后显示"
          />
          {clearable && (
            <Button
              type="button"
              variant="outline"
              disabled={!draft.eventGroup}
              onClick={() => change({ ...draft, eventGroup: '' })}
            >
              清空
            </Button>
          )}
        </div>
      </div>
      <label className="field">
        开始领取
        <Input type="datetime-local" step="any" {...field('startsAt')} required />
      </label>
      <label className="field">
        截止领取
        <Input type="datetime-local" step="any" {...field('endsAt')} required />
      </label>
    </fieldset>
  )
}

export function eventBody(draft: Draft, contest?: Contest) {
  return contestPayload({ ...draft, name: draft.name.trim(), eventGroup: draft.eventGroup.trim() }, contest)
}

export function EventForm({
  contest,
  api,
  close,
  saved,
}: {
  contest?: Contest
  api: AdminApi
  close: () => void
  saved: (details: ContestDetails) => void
}) {
  const [draft, change] = useState(() => contestDraft(contest))
  const { busy, error, run, setError } = useTask()
  const unchanged = !Object.keys(contestChanges(draft, contest && contestDraft(contest))).length
  function save() {
    const body = eventBody(draft, contest)
    if (!body) return setError('请填写赛事名称，并确保截止时间晚于开始时间。')
    void run(async () => {
      const result = await api<ContestDetails>(contest ? '/events/' + contest.id + '/edit' : '/events', body)
      saved({ ...result, eventGroup: result.eventGroup ?? '' })
    })
  }
  return (
    <Modal title={contest ? '编辑赛事' : '新建赛事'} busy={busy} close={close}>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          save()
        }}
      >
        <EventFields draft={draft} change={change} busy={busy} clearable={!!contest?.eventGroup} />
        {contest && <p className="muted">未领取且未撤销的兑换码按新时段生效。已发送的邮件不会自动更新。</p>}
        {contest?.eventGroup && !draft.eventGroup.trim() && <p role="status">保存后将清空赛事群。</p>}
        <Feedback error={error} />
        <Actions busy={busy} close={close} disabled={unchanged}>
          {contest ? '保存修改' : '创建赛事'}
        </Actions>
      </form>
    </Modal>
  )
}
