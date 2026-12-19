import type { AdminApi } from './api'
import type { Participant } from './roster'

export const mailStatuses = {
  unsent: '待发送', queued: '排队中', sending: '发送中', accepted: '已受理',
  delivered: '已送达', failed: '发送失败', unknown: '结果未知', cancelled: '已取消', previous_address: '旧邮箱记录',
}
export const mailFilters = { ...mailStatuses, none: '无可用码' }

export const mailActions = { send: '发送邮件', refresh: '查询投递', resend: '补发邮件' }
export type MailAction = keyof typeof mailActions

interface Delivery {
  id: number
  tokenId: number | null
  status: keyof typeof mailStatuses
  updatedAt: string | null
  jobId: number | null
  eligible: boolean
  canRefresh: boolean
}

export interface QueueProgress {
  id: number
  total: number
  queued: number
  sending: number
  processed: number
  cancelled: number
  paused: boolean
}

export type QueueAction = 'pause' | 'resume' | 'cancel'
export interface CancelPlan { id: number; count: number; reviewed: boolean }

export function processedPercent(queue: QueueProgress) {
  return queue.total ? Math.floor(queue.processed * 1000 / queue.total) / 10 : 0
}

export function queueRequest(queue: QueueProgress, action: QueueAction, plan?: CancelPlan) {
  if (!validId(queue.id) || queue.queued <= 0) return
  if (action === 'cancel') {
    if (!plan?.reviewed || plan.id !== queue.id || plan.count < queue.queued) return
  } else if (queue.paused !== (action === 'resume')) return
  return { queueId: queue.id }
}

export interface MailReport {
  enabled: boolean
  rows: Delivery[]
  mailIntervalSeconds: number
  queue: QueueProgress
  cursor: string
  pendingChecks: boolean
}

export function mailState(report: MailReport) {
  const rows = new Map<number, Delivery>()
  for (const { id, tokenId, status, updatedAt, jobId, eligible, canRefresh } of report.rows) {
    if (!Object.hasOwn(mailStatuses, status) || (status === 'unsent' && (!eligible || !validId(tokenId)))) continue
    rows.set(id, { id, tokenId, status, updatedAt, jobId, eligible, canRefresh })
  }
  return {
    enabled: report.enabled === true, rows, mailIntervalSeconds: report.mailIntervalSeconds, queue: report.queue,
    cursor: report.cursor ?? '', pendingChecks: report.pendingChecks === true,
  }
}
export type MailState = ReturnType<typeof mailState>

export function mailProgressPath(contestId: number, cursor: string) {
  return '/events/' + contestId + '/mail/progress?cursor=' + encodeURIComponent(cursor)
}

export function mailPollDelay({ queue, enabled, pendingChecks }: MailState) {
  if (!enabled) return 0
  if (queue.sending > 0 || (queue.queued > 0 && !queue.paused)) return 2500
  return queue.queued > 0 || pendingChecks ? 12000 : 0
}

// 仅保留当前筛选下仍对应同一码和同一发信任务的选手，不自动勾选新进入筛选范围的人。
export function retainMailSelection(previous: MailState, next: MailState, visible: Participant[], selected: ReadonlySet<number>) {
  const kept = new Set<number>()
  for (const { id } of visible) {
    if (!selected.has(id)) continue
    const before = previous.rows.get(id)
    const after = next.rows.get(id)
    if (before?.tokenId === after?.tokenId && before?.jobId === after?.jobId) kept.add(id)
  }
  return kept
}

export function mailCounts(state: MailState, people: Participant[]) {
  const counts: Record<string, number> = { unsent: 0, accepted: 0, delivered: 0, failed: 0 }
  for (const person of people) {
    const status = state.rows.get(person.id)?.status ?? 'none'
    counts[status] = (counts[status] ?? 0) + 1
  }
  return counts
}

function validId(id: number | null) {
  return id !== null && Number.isSafeInteger(id) && id > 0
}

export function canMail(state: MailState, row: Participant, action: MailAction) {
  const delivery = state.rows.get(row.id)
  if (!state.enabled || !delivery || !validId(row.id)) return false
  if (action === 'refresh') return delivery.canRefresh === true
  if (delivery.eligible !== true || row.status !== 'issued' || !row.studentId) return false
  if (action === 'send') return delivery.status === 'unsent' && validId(delivery.tokenId)
    && (state.queue?.id === 0 || validId(state.queue?.id))
  return validId(delivery.jobId) && ['accepted', 'delivered', 'failed', 'unknown', 'previous_address'].includes(delivery.status)
}

export const mailBatchLimit = 5000

export function validInterval(seconds: unknown): seconds is number {
  return typeof seconds === 'number' && Number.isInteger(seconds) && seconds >= 1 && seconds <= 3600
}

export async function saveInterval(api: AdminApi, contestId: number, seconds: number) {
  if (!validInterval(seconds)) throw new Error('间隔须为 1 至 3600 的整数。')
  const result = await api<{ mailIntervalSeconds: number }>('/events/' + contestId + '/mail/interval', { seconds })
  if (result.mailIntervalSeconds !== seconds) throw new Error('未确认保存结果。')
  return result.mailIntervalSeconds
}

export function mailRequest(state: MailState, people: Participant[], action: MailAction) {
  if (!people.length || people.length > mailBatchLimit || !people.every(row => canMail(state, row, action))) return
  const ids = people.map(row => row.id)
  if (new Set(ids).size !== ids.length) return
  // 始终使用名单加载时的队列版本，进度轮询不能更新待确认请求。
  const body = action === 'send' ? { ids, tokenIds: ids.map(id => state.rows.get(id)!.tokenId!), queueId: state.queue.id }
    : action === 'resend' ? { ids, jobIds: ids.map(id => state.rows.get(id)!.jobId!) } : { ids }
  return { action, body, reviewed: false, recipients: ids.length === 1 ? people[0].email : ids.length + ' 位选手' }
}

export type MailPlan = NonNullable<ReturnType<typeof mailRequest>>

export function mailSubmission(plan: MailPlan) {
  if (plan.action !== 'resend') return plan.body
  if (plan.reviewed === true) return { ...plan.body, confirmResend: true }
}
