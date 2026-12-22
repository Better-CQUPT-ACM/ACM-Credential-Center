import type { AdminApi } from './api'
import type { Participant } from './roster'

export const mailKinds = { claim: '账号通知', promotion: '晋级通知', award: '获奖通知' }
export type MailKind = keyof typeof mailKinds
export type ListKind = Exclude<MailKind, 'claim'>
export type ListAction = 'add' | 'edit' | 'remove'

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
  entryId?: number
  detail?: string
  sentDetail?: string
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
  kind: MailKind
  templateId?: string
  enabled: boolean
  rows: Delivery[]
  mailIntervalSeconds: number
  queue: QueueProgress
  cursor: string
  pendingChecks: boolean
}

export function mailState(report: MailReport, expectedKind?: MailKind) {
  const kind = report.kind ?? 'claim'
  if (!Object.hasOwn(mailKinds, kind) || (expectedKind && expectedKind !== kind)) throw new Error('邮件类型不匹配')
  const rows = new Map<number, Delivery>()
  for (const { id, tokenId, entryId, detail, sentDetail, status, updatedAt, jobId, eligible, canRefresh } of report.rows) {
    if (!Object.hasOwn(mailStatuses, status) || (kind === 'claim' && status === 'unsent' && (!eligible || !validId(tokenId)))) continue
    rows.set(id, { id, tokenId, entryId, detail, sentDetail, status, updatedAt, jobId, eligible, canRefresh })
  }
  return {
    kind, templateId: report.templateId, enabled: report.enabled === true, rows, mailIntervalSeconds: report.mailIntervalSeconds, queue: report.queue,
    showDelivery: report.enabled === true || report.rows.some(row => row.jobId),
    cursor: report.cursor ?? '', pendingChecks: report.pendingChecks === true,
  }
}
export type MailState = ReturnType<typeof mailState>

export function mailPath(contestId: number, kind: MailKind, action?: MailAction | ListAction | 'progress') {
  return '/events/' + contestId + '/mail' + (action ? '/' + action : '') + (kind === 'claim' ? '' : '?kind=' + kind)
}

export function mailProgressPath(contestId: number, cursor: string, kind: MailKind = 'claim') {
  return mailPath(contestId, kind, 'progress') + (kind === 'claim' ? '?' : '&') + 'cursor=' + encodeURIComponent(cursor)
}

export function mailPollDelay({ queue, enabled, pendingChecks }: MailState) {
  if (!enabled) return 0
  if (queue.sending > 0 || (queue.queued > 0 && !queue.paused)) return 2500
  return queue.queued > 0 || pendingChecks ? 12000 : 0
}

// 名单内容、兑换码或发信任务变化时取消勾选，不自动勾选新进入筛选范围的人。
export function retainMailSelection(previous: MailState, next: MailState, visible: Participant[], selected: ReadonlySet<number>) {
  const kept = new Set<number>()
  for (const { id } of visible) {
    if (!selected.has(id)) continue
    const before = previous.rows.get(id)
    const after = next.rows.get(id)
    if (before?.entryId === after?.entryId && before?.tokenId === after?.tokenId && before?.jobId === after?.jobId) kept.add(id)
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

function validId(id: number | null | undefined) {
  return typeof id === 'number' && Number.isSafeInteger(id) && id > 0
}

export function canManageEntry(state: MailState, row: Participant) {
  const entry = state.rows.get(row.id)
  if (state.kind === 'claim' || !validId(row.id) || !entry || !validId(entry.entryId)) return false
  return entry.status !== 'queued' && entry.status !== 'sending'
}

export function canMail(state: MailState, row: Participant, action: MailAction) {
  const delivery = state.rows.get(row.id)
  if (!state.enabled || !delivery || !validId(row.id)) return false
  if (action === 'refresh') return delivery.canRefresh === true
  if (delivery.eligible !== true) return false
  if (state.kind === 'claim' ? row.status !== 'issued' || !row.studentId : !validId(delivery.entryId)) return false
  if (action === 'send') return delivery.status === 'unsent' && (state.kind !== 'claim' || validId(delivery.tokenId))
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

function planFor(kind: MailKind, people: Participant[], action: MailAction | ListAction, state?: MailState) {
  if (!people.length || people.length > mailBatchLimit) return
  const ids = people.map(row => row.id)
  if (new Set(ids).size !== ids.length) return
  // 一并冻结核对内容和版本号，进度轮询不能更新待确认请求。
  const body: { ids: number[]; entryIds?: number[]; queueId?: number; tokenIds?: number[]; jobIds?: number[] } = { ids }
  if (state && action !== 'refresh') {
    const { rows } = state
    if (kind !== 'claim') body.entryIds = ids.map(id => rows.get(id)!.entryId!)
    if (action === 'send') {
      body.queueId = state.queue.id
      if (kind === 'claim') body.tokenIds = ids.map(id => rows.get(id)!.tokenId!)
    } else if (action === 'resend') body.jobIds = ids.map(id => rows.get(id)!.jobId!)
  }
  const recipients = people.map(({ id, name, studentId, email }) => {
    const entry = state?.rows.get(id)
    return { id, name, studentId, email, detail: entry?.detail ?? '', sentDetail: entry?.sentDetail }
  })
  const nextEventName = kind === 'promotion' && action === 'edit' ? recipients[0].detail : ''
  return { action, kind, body, reviewed: false, recipients, nextEventName }
}

export type MailPlan = NonNullable<ReturnType<typeof planFor>>

export function mailRequest(state: MailState, people: Participant[], action: MailAction) {
  if (people.every(row => canMail(state, row, action))) return planFor(state.kind, people, action, state)
}

export function listRequest(kind: ListKind, people: Participant[], action: ListAction, state?: MailState) {
  if (state && state.kind !== kind) return
  if (action === 'add') {
    if (people.every(row => validId(row.id) && !state?.rows.has(row.id))) return planFor(kind, people, action)
    return
  }
  if (!state || (action === 'edit' && people.length !== 1)) return
  if (people.every(row => canManageEntry(state, row))) return planFor(kind, people, action, state)
}

export const invalidMailDetail = '请填写 1 至 128 个字符，不含控制或隐藏字符。'

export function validMailDetail(value: string) {
  const trimmed = value.trim()
  return trimmed.length > 0 && [...trimmed].length <= 128 && !/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u.test(value)
}

type AwardRecipient = MailPlan['recipients'][number]

export function awardSummary(people: AwardRecipient[]) {
  const counts = new Map<string, number>()
  let missing = 0, invalid = 0, first = -1
  people.forEach(({ detail }, index) => {
    const name = detail.trim()
    if (validMailDetail(detail)) counts.set(name, (counts.get(name) ?? 0) + 1)
    else {
      if (first < 0) first = index
      if (name) invalid++
      else missing++
    }
  })
  return { counts, missing, invalid, first }
}

// 只生成待核对的修改。表格中的学号必须精确匹配本批选手，不能按行号配对。
export function awardBatch(people: AwardRecipient[], text: string, byStudent: boolean) {
  const changes: [AwardRecipient, string][] = []
  const errors: string[] = []
  if (byStudent) {
    const byID = new Map(people.map(person => [person.studentId, person]))
    const lines = new Map<string, number>()
    text.split(/\r\n?|\n/).forEach((line, index) => {
      if (!line.trim() && !line.includes('\t')) return
      const cells = line.split('\t')
      const id = cells[0].trim(), award = cells[1] ?? ''
      if (!index && cells.length === 2 && id === '学号' && award.trim() === '奖项') return
      const row = '第 ' + (index + 1) + ' 行'
      const person = byID.get(id)
      if (cells.length > 2) errors.push(row + ' 请只粘贴学号和奖项两列')
      else if (!id) errors.push(row + ' 漏填学号')
      else if (lines.has(id)) errors.push(row + ' 学号与第 ' + lines.get(id) + ' 行重复')
      else if (!person) errors.push(row + ' 学号未匹配到本批选手')
      else if (!award.trim()) errors.push(row + ' 漏填奖项')
      else if (!validMailDetail(award)) errors.push(row + ' 奖项格式无效')
      else changes.push([person, award.trim()])
      if (id && !lines.has(id)) lines.set(id, index + 1)
    })
    if (!errors.length && !changes.length) errors.push('请粘贴学号和奖项两列数据。')
  } else if (validMailDetail(text)) {
    const award = text.trim()
    for (const person of people) changes.push([person, award])
  } else errors.push(invalidMailDetail)
  if (errors.length) changes.length = 0
  const overwritten = changes.filter(([person, award]) => {
    const old = person.detail.trim()
    return old && old !== award
  }).length
  return {
    count: changes.length, errors, overwritten,
    apply() {
      for (const [person, award] of changes) person.detail = award
    },
  }
}

export function mailSubmission(plan: MailPlan) {
  const { action, body, kind } = plan
  if (action === 'resend') return plan.reviewed ? { ...body, confirmResend: true } : undefined
  if (action !== 'add' && action !== 'edit') return body
  if (kind === 'promotion') {
    if (validMailDetail(plan.nextEventName)) return { ...body, nextEventName: plan.nextEventName.trim() }
    return
  }
  if (plan.recipients.every(r => validMailDetail(r.detail))) {
    return { ...body, awards: plan.recipients.map(r => r.detail.trim()) }
  }
}
