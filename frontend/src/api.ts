export class RequestError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

export function explain(error: unknown) {
  return error instanceof RequestError ? error.message : '连接中断，请检查网络后重试。'
}

export interface Credentials { username: string; password: string }
export interface ContestPass extends Credentials {
  name?: string
  eventName?: string
  eventGroup?: string
  room?: string
}

export function validStudentId(value: string) {
  return !!value && [...value].length <= 64 && !/[\s\uFFFD\p{Cc}\p{Cf}]/u.test(value)
}

export async function claimCredentials(studentId: string, code: string): Promise<ContestPass> {
  studentId = studentId.trim()
  const invalid = new RequestError(400, '无法领取，请检查学号和兑换码或联系组委会')
  if (!validStudentId(studentId) || !code.trim()) throw invalid
  let status = 502
  try {
    const result = await request<ContestPass | null | undefined>('/claim', { studentId, code: code.trim() })
    if (typeof result?.username === 'string' && result.username.trim()
      && typeof result.password === 'string' && result.password.trim()) {
      const pass: ContestPass = { username: result.username, password: result.password }
      for (const key of ['name', 'eventName', 'eventGroup', 'room'] as const) {
        const value = result[key]
        if (typeof value === 'string' && value.trim()) pass[key] = value.trim()
      }
      return pass
    }
  } catch (e) {
    if (e instanceof RequestError) {
      if (e.status === 400) throw invalid
      if (e.status === 429) throw new RequestError(429, '请求过于频繁，请稍后再试。')
      status = e.status
    }
  }
  // 服务器可能已经核销兑换码，不自动重试，也不展示响应中的异常内容。
  throw new RequestError(status, '无法确认领取结果，请联系组委会。')
}

export type AdminApi = <T>(path: string, body?: object, csv?: boolean, signal?: AbortSignal) => Promise<T>

export function renewsSession(path: string) {
  return !path.split('?', 1)[0].endsWith('/mail/progress')
}

export function auditPath(startDate: string, endDate: string) {
  if (!startDate && !endDate) return '/audit'
  const params = new URLSearchParams()
  const start = startDate ? new Date(startDate + 'T00:00:00').getTime() : undefined
  // 在本地日历上进到下一天零点，夏令时切换日未必有 24 小时。
  const end = endDate ? new Date(endDate + 'T00:00:00').setHours(24, 0, 0, 0) : undefined
  if (Number.isNaN(start) || Number.isNaN(end)) throw new RequestError(400, '日期格式无效。')
  if (start !== undefined && end !== undefined && start >= end) throw new RequestError(400, '结束日期不能早于开始日期。')
  if (start !== undefined) params.set('from', String(start))
  if (end !== undefined) params.set('to', String(end))
  return '/audit?' + params.toString()
}

export async function deleteAudit(api: AdminApi, ids: number[]) {
  if (!ids.length || ids.length > 200 || ids.some(id => !Number.isSafeInteger(id) || id < 1)
    || new Set(ids).size !== ids.length) throw new RequestError(400, '日志选择无效，请刷新后重试。')
  await api('/audit/delete', { ids })
}

export async function adminSession(credentials?: Credentials): Promise<string> {
  if (credentials) await request<void>('/admin/login', credentials)
  const session = await request<{ csrf: string }>('/admin/session')
  if (!session?.csrf) throw new RequestError(401, '登录状态无效，请重新登录。')
  return session.csrf
}

export function loginError(error: unknown) {
  return error instanceof RequestError && error.status === 401 ? '账号或密码错误。' : explain(error)
}

export async function request<T>(path: string, body?: object, csrf?: string, csv = false, signal?: AbortSignal): Promise<T> {
  const headers = new Headers()
  if (body && csrf) headers.set('X-CSRF-Token', csrf)
  const multipart = body instanceof FormData
  if (body && !multipart) headers.set('Content-Type', 'application/json')
  const res = await fetch('/api' + path, {
    signal,
    method: body ? 'POST' : 'GET',
    body: multipart ? body : JSON.stringify(body),
    headers,
    cache: 'no-store',
    credentials: 'same-origin',
    mode: 'same-origin',
    redirect: 'error',
    // 同源 POST 保留 Origin 供服务端校验。兑换码只放在请求体。
    referrerPolicy: 'same-origin',
  })
  if (!res.ok) {
    const detail = await res.json().catch(() => null)
    const fallback = res.status === 429 ? '请求过于频繁，请稍后再试。' : '请求失败，请稍后再试。'
    throw new RequestError(res.status, detail?.error || fallback)
  }
  if (csv) {
    if (res.status !== 200 || !/^text\/csv(?:;|$)/i.test(res.headers.get('Content-Type') ?? '')) {
      throw new RequestError(502, '下载内容异常，请刷新名单核对发码状态。')
    }
    return await res.blob() as T
  }
  if (res.status === 204) return undefined as T
  return res.json()
}
