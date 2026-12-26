import { useEffect, useEffectEvent, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Progress } from '@/components/ui/progress'
import {
  mailPollDelay,
  mailProgressPath,
  mailState,
  processedPercent,
  queueRequest,
  type CancelPlan,
  type MailReport,
  type MailState,
  type QueueAction,
} from './mail'
import { Actions, Modal, type PanelProps } from './shared'

type Props = Pick<PanelProps, 'api' | 'contest'> & {
  mail: MailState
  busy: boolean
  sync: (previous: MailState, next: MailState) => void
  control: (action: QueueAction, body: { queueId: number }) => void
}

export default function MailQueue({ api, contest, mail, busy, sync, control }: Props) {
  const { queue } = mail
  const [cancel, setCancel] = useState<CancelPlan>()
  const [failed, setFailed] = useState(false)
  const [visible, setVisible] = useState(!document.hidden)
  const stale = cancel && (cancel.id !== queue.id || !queue.queued || queue.queued > cancel.count)
  const update = useEffectEvent(sync)
  useEffect(() => {
    const change = () => setVisible(!document.hidden)
    document.addEventListener('visibilitychange', change)
    return () => document.removeEventListener('visibilitychange', change)
  }, [])
  useEffect(() => {
    const delay = mailPollDelay(mail)
    setFailed(false)
    if (!visible || busy || !delay) return
    const controller = new AbortController()
    const { signal } = controller
    const path = mailProgressPath(contest.id, mail.cursor, mail.kind)
    async function poll() {
      try {
        const report = await api<MailReport | undefined>(path, undefined, undefined, signal)
        if (signal.aborted) return
        setFailed(false)
        if (report) return update(mail, mailState(report, mail.kind))
        timer = window.setTimeout(poll, delay)
      } catch {
        if (signal.aborted) return
        setFailed(true)
        timer = window.setTimeout(poll, 12000)
      }
    }
    let timer = window.setTimeout(poll, delay)
    return () => {
      clearTimeout(timer)
      controller.abort()
    }
  }, [api, mail, contest.id, visible, busy])
  function submit(action: QueueAction) {
    const body = queueRequest(queue, action, cancel)
    if (!body) return
    setCancel(undefined)
    control(action, body)
  }
  return (
    <>
      {queue.total > 0 && (
        <section className="stack gap-2 border-t pt-4" aria-label="本轮邮件进度">
          <p className="muted">本场所有通知共用队列。暂停、继续和取消会影响全部类型的邮件。</p>
          <div className="row spread">
            <b>
              本轮已处理 {queue.processed} / {queue.total}（{processedPercent(queue)}%）
            </b>
            <span>
              排队中 {queue.queued} · 发送中 {queue.sending} · 已取消 {queue.cancelled}
            </span>
            {queue.queued > 0 ? (
              <div className="row">
                <Button variant="outline" disabled={busy} onClick={() => submit(queue.paused ? 'resume' : 'pause')}>
                  {queue.paused ? '继续发送' : '暂停发送'}
                </Button>
                <Button
                  variant="destructive"
                  disabled={busy}
                  onClick={() => setCancel({ id: queue.id, count: queue.queued, reviewed: false })}
                >
                  取消发送
                </Button>
              </div>
            ) : (
              !queue.sending && <span>已结束</span>
            )}
          </div>
          <Progress value={processedPercent(queue)} aria-label="邮件处理进度" />
        </section>
      )}
      {failed && (
        <small className="error" role="status">
          邮件状态更新失败，稍后自动重试。
        </small>
      )}
      {cancel && (
        <Modal title="取消发送" busy={busy} close={() => setCancel(undefined)}>
          <p>
            当前赛事「{contest.name}」有 {cancel.count} 封邮件待发送。取消范围包括本场全部类型的通知，不受名单筛选影响。
          </p>
          <p className="error">仅取消仍在排队的邮件。发送中或已提交腾讯云 SES 的邮件无法撤回。</p>
          {stale ? (
            <p className="error" role="alert">
              队列已变化，请关闭后重新核对。
            </p>
          ) : (
            <label className="row">
              <Checkbox
                disabled={busy}
                checked={cancel.reviewed}
                onCheckedChange={(v) => setCancel({ ...cancel, reviewed: v === true })}
              />
              已核对数量，确认取消待发邮件
            </label>
          )}
          <Actions
            busy={busy}
            danger
            cancel="返回"
            close={() => setCancel(undefined)}
            disabled={stale || !cancel.reviewed}
            onConfirm={() => submit('cancel')}
          >
            确认取消发送
          </Actions>
        </Modal>
      )}
    </>
  )
}
