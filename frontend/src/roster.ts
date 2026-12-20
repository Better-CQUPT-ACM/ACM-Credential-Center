import type { MailState } from './mail'

export const statuses = {
  pending: '待签发', issued: '已签发', claimed: '已领取', revoked: '已撤销', expired: '已过期',
}

export interface ContestDetails {
  name: string
  eventGroup?: string
  startsAt: string
  endsAt: string
}

export interface Contest extends ContestDetails {
  id: number
  total: number
  claimed: number
  mailIntervalSeconds: number
}

function localTime(value: string) {
  const date = new Date(value)
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000)
  return local.toISOString().slice(0, date.getMilliseconds() ? 23 : date.getSeconds() ? 19 : 16)
}

export function contestDraft(contest?: ContestDetails) {
  return {
    name: contest?.name ?? '',
    eventGroup: contest?.eventGroup ?? '',
    startsAt: contest ? localTime(contest.startsAt) : '',
    endsAt: contest ? localTime(contest.endsAt) : '',
  }
}

export function contestChanges(draft: Required<ContestDetails>, original?: Required<ContestDetails>) {
  const changes: Partial<ContestDetails> = {}
  for (const key of ['name', 'eventGroup', 'startsAt', 'endsAt'] as const) {
    if (draft[key] !== original?.[key]) changes[key] = draft[key]
  }
  return changes
}

export function windowStatus(contest: Contest, now: number) {
  if (now < Date.parse(contest.startsAt)) return '未开始'
  return now < Date.parse(contest.endsAt) ? '领取中' : '已截止'
}

export const profileColumns = {
  name: '姓名', studentId: '学号', email: '邮箱', category: '类别', college: '学院', examRoom: '考场号',
}
const profileKeys = Object.keys(profileColumns) as (keyof typeof profileColumns)[]

export type Profile = Record<keyof typeof profileColumns, string>
export interface Participant extends Profile {
  id: number
  hasAccount: boolean
  hasPassword: boolean
  credentialVersion: number
  status: keyof typeof statuses
  claimedAt: string | null
}

export const importFields = {
  name: profileColumns.name, studentId: profileColumns.studentId, email: profileColumns.email,
  username: '账户', password: '密码',
  category: profileColumns.category, college: profileColumns.college, examRoom: profileColumns.examRoom,
}
export const importHeader = Object.values(importFields).join(',')
export const templateCsv = '\uFEFF' + importHeader + '\r\n'

export function requiredField(key: string, original?: Profile) {
  // 旧名单可能缺少姓名或学号，允许单独修正其他字段。
  if (key === 'name' || key === 'studentId') return original?.[key] !== ''
  return key === 'email'
}

// 列表和预览共用展示字段白名单。旧数据缺失的资料留空。
export function profile(row: Partial<Profile>): Profile {
  const fields = {} as Profile
  for (const key of profileKeys) fields[key] = row[key] ?? ''
  return fields
}

export function profileChanges(draft: Profile, original: Profile) {
  const changes: Partial<Profile> = {}
  for (const key of profileKeys) {
    const value = draft[key].trim()
    if (value !== original[key]) changes[key] = value
  }
  return changes
}

export function participant(row: Participant): Participant {
  const { id, status, claimedAt, hasAccount, hasPassword, credentialVersion } = row
  return { ...profile(row), id, status, claimedAt, hasAccount, hasPassword, credentialVersion }
}

export const credentialStates = { empty: '均未填', noAccount: '缺账号', noPassword: '缺密码', complete: '已齐全' }
export function credentialState({ hasAccount, hasPassword }: Participant) {
  return hasAccount ? (hasPassword ? 'complete' : 'noPassword') : (hasPassword ? 'noAccount' : 'empty')
}

export type Filters = Record<keyof Profile, string | null> & { query: string; status: string; mail: string; credentials: string }

export function emptyFilters(): Filters {
  return { ...profile({}), query: '', status: '', mail: '', credentials: '' }
}

export function filterOptions(rows: Participant[]) {
  const collator = new Intl.Collator('zh-CN', { numeric: true })
  return profileKeys.map(key => {
    const values = new Set(rows.map(row => row[key]))
    const missing = values.delete('')
    return { key, label: profileColumns[key], more: requiredField(key), missing, values: [...values].sort(collator.compare) }
  })
}

export function filterRoster(rows: Participant[], filters: Filters, mail?: MailState) {
  const needle = filters.query.trim().toLowerCase()
  return rows.filter(row => (!filters.status || (filters.status === 'unclaimed' ? row.status !== 'claimed' : row.status === filters.status))
    && (!filters.credentials || credentialState(row) === filters.credentials)
    && (!filters.mail || (mail?.rows.get(row.id)?.status ?? 'none') === filters.mail)
    && profileKeys.every(key => filters[key] === '' || (row[key] || null) === filters[key])
    && (!needle || profileKeys.some(key => row[key].toLowerCase().includes(needle))))
}

export function selectMatching(rows: Participant[], checked: boolean) {
  return new Set(checked ? rows.map(row => row.id) : [])
}

export const operations = { generate: '生成账号密码', issue: '签发', export: '导出兑换码', reissue: '换码', revoke: '撤销', delete: '删除' }
export type Operation = keyof typeof operations | 'student-id'

export function eligible(row: Participant, action: Operation) {
  const { status, studentId } = row
  if (action === 'delete') return true
  if (action === 'student-id') return !studentId && status !== 'claimed'
  if (action === 'revoke') return status === 'issued'
  const available = status === 'pending' || status === 'revoked'
  if (action === 'generate') return available
  if (!studentId || credentialState(row) !== 'complete') return false
  return action === 'issue' ? available : status === 'issued'
}

export const rosterBatchLimit = 5000
export function batchOperations(rows: Participant[]) {
  const modes = Object.keys(operations) as (keyof typeof operations)[]
  if (!rows.length || rows.length > rosterBatchLimit) return []
  return modes.filter(mode => rows.every(row => eligible(row, mode)))
}

export class CodeFileError extends Error {}

// 只解析服务端生成的两列发信文件，整批校验通过后才展示。
export function parseCodes(csv: string, selected: Participant[]) {
  const [header, ...lines] = csv.replace(/^\uFEFF/, '').trimEnd().split(/\r?\n/)
  if (header !== 'email,code' || lines.length !== selected.length) throw new CodeFileError('兑换码文件格式异常')
  // 后端按请求编号的顺序输出，允许不同学号共用邮箱。
  return lines.map((line, i) => {
    const match = /^(?:"((?:[^"]|"")*)"|([^",]+)),(C[\w-]{43})$/.exec(line)
    const email = match?.[1]?.replaceAll('""', '"') ?? match?.[2]
    if (!match || !email || selected[i].email !== email) throw new CodeFileError('兑换码与选手不匹配')
    return { id: selected[i].id, studentId: selected[i].studentId, email, code: match[3] }
  })
}

export function summary(rows: Participant[]) {
  const total = rows.length
  const claimed = rows.filter(row => row.status === 'claimed').length
  const rate = total ? Number((claimed * 100 / total).toFixed(2)) + '%' : '—'
  return { total, claimed, remaining: total - claimed, rate }
}

export function unclaimedCsv(rows: Participant[]) {
  const lines = rows.filter(row => row.status !== 'claimed').map(({ email }) => {
    if (/^\s*[=+\-@＝＋－＠]|[\t\r\n]/u.test(email)) throw new Error('邮箱中含表格公式起始字符或控制符，已取消导出。')
    return '"' + email.replaceAll('"', '""') + '"'
  })
  return '\uFEFFemail\r\n' + lines.join('\r\n') + '\r\n'
}

export function dateText(date: string) {
  return new Date(date).toLocaleString('zh-CN', { hour12: false })
}

export function download(file: Blob, filename: string) {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(file)
  link.download = filename
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}
