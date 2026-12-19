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
const optionalKeys = ['category', 'college', 'examRoom'] as const

export type Profile = Record<keyof typeof profileColumns, string>
export interface Participant extends Profile {
  id: number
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
  return !optionalKeys.some(optional => optional === key)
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
    const value = key === 'studentId' ? draft[key] : draft[key].trim()
    if (value !== original[key]) changes[key] = value
  }
  return changes
}

export function participant(row: Participant): Participant {
  return { ...profile(row), id: row.id, status: row.status, claimedAt: row.claimedAt }
}

type Filters = Record<keyof Profile, string | null> & { query: string; status: string; mail: string }

export function emptyFilters(): Filters {
  return { ...profile({}), query: '', status: '', mail: '' }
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
    && (!filters.mail || (mail?.rows.get(row.id)?.status ?? 'none') === filters.mail)
    && profileKeys.every(key => filters[key] === '' || (row[key] || null) === filters[key])
    && (!needle || profileKeys.some(key => row[key].toLowerCase().includes(needle))))
}

export function selectMatching(rows: Participant[], checked: boolean) {
  return new Set(checked ? rows.map(row => row.id) : [])
}

export const operations = { issue: '签发', export: '导出', reissue: '换码', revoke: '撤销', delete: '删除' }
export type Operation = keyof typeof operations | 'student-id'

export function eligible({ status, studentId }: Participant, action: Operation) {
  if (action === 'delete') return true
  if (action === 'student-id') return !studentId && status !== 'claimed'
  if (action === 'revoke') return status === 'issued'
  if (!studentId) return false
  return action === 'issue' ? status === 'pending' || status === 'revoked' : status === 'issued'
}

// 只解析服务端生成的两列发信文件，整批校验通过后才展示。
export function parseCodes(csv: string, selected: Participant[]) {
  const [header, ...lines] = csv.replace(/^\uFEFF/, '').trimEnd().split(/\r?\n/)
  if (header !== 'email,code' || lines.length !== selected.length) throw new Error('兑换码文件格式异常')
  const emails = new Set(selected.map(row => row.email))
  return lines.map(line => {
    const match = /^(?:"((?:[^"]|"")*)"|([^",]+)),(C[\w-]{43})$/.exec(line)
    const email = match?.[1]?.replaceAll('""', '"') ?? match?.[2]
    if (!match || !email || !emails.delete(email)) throw new Error('兑换码与选手不匹配')
    return { email, code: match[3] }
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
