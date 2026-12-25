import { test } from 'node:test'
import assert from 'node:assert/strict'
import { adminSession, auditPath, claimCredentials, deleteAudit, loginError, request, RequestError, validStudentId } from '../src/api.ts'
import { canMail, canManageEntry, listRequest, mailCounts, mailPath, mailPollDelay, mailProgressPath, mailRequest, mailState, mailStatuses, mailSubmission,
  processedPercent, queueRequest, retainMailSelection, saveInterval, validInterval, validMailDetail } from '../src/mail.ts'
import { batchOperations, contestChanges, contestDraft, contestPayload, copySelection, eligible, emptyFilters, filterOptions, filterRoster, importFields, importForm, parseCodes, participant, profile,
  profileChanges, profileColumns, requiredField, selectMatching, statuses, summary, templateCsv, unclaimedCsv, windowStatus } from '../src/roster.ts'

const people = Object.keys(statuses).map((status, id) => ({ id, status, email: status + '@example.com', claimedAt: null, hasAccount: true, hasPassword: true }))

test('管理员登录原样提交账号密码，成功后再取会话和 CSRF', async t => {
  const credentials = { username: 'example', password: ' dummy ' }
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    assert.equal(init.credentials, 'same-origin')
    assert.equal(init.cache, 'no-store')
    if (url === '/api/admin/login') {
      assert.equal(init.method, 'POST')
      assert.deepEqual(JSON.parse(init.body), credentials)
      return new Response(null, { status: 204 })
    }
    assert.equal(url, '/api/admin/session')
    assert.equal(init.method, 'GET')
    assert.equal(init.body, undefined)
    return Response.json({ csrf: 'example', remainingMs: 604799999 })
  })
  assert.deepEqual(await adminSession(credentials), { csrf: 'example', remainingMs: 604799999 })
  assert.deepEqual(fetch.mock.calls.map(call => call.arguments[0]), ['/api/admin/login', '/api/admin/session'])
})

test('密码验证失败统一提示，不再请求会话或自动重试', async t => {
  t.mock.method(globalThis, 'fetch', async () => Response.json({ error: '拒绝访问' }, { status: 401 }))
  await assert.rejects(adminSession({ username: 'example', password: 'dummy' }),
    e => e.status === 401 && loginError(e) === '账号或密码错误。')
  assert.equal(fetch.mock.callCount(), 1)
})

test('重新打开后台沿用服务器剩余期限，缺少 CSRF 或会话已到期时拒绝进入', async t => {
  let result = { csrf: 'current', remainingMs: 1234 }
  t.mock.method(globalThis, 'fetch', async url => {
    assert.equal(url, '/api/admin/session')
    return Response.json(result)
  })
  assert.deepEqual(await adminSession(), result)
  assert.equal(fetch.mock.callCount(), 1)
  for (result of [{ remainingMs: 1234 }, { csrf: 'current' }, { csrf: 'current', remainingMs: 0 }]) {
    await assert.rejects(adminSession(), { status: 401 })
  }
})

test('日志日期以本地日历计算，支持单边、同日、跨月和清空筛选', () => {
  const from = new Date(2028, 1, 29).getTime()
  const to = new Date(2028, 2, 1).getTime()
  assert.equal(auditPath('', ''), '/audit')
  assert.equal(auditPath('2028-02-29', ''), '/audit?from=' + from)
  assert.equal(auditPath('', '2028-02-29'), '/audit?to=' + to)
  assert.equal(auditPath('2028-02-29', '2028-02-29'), '/audit?from=' + from + '&to=' + to)
  assert.throws(() => auditPath('2028-03-01', '2028-02-29'), { status: 400 })
  assert.throws(() => auditPath('bad', ''), { status: 400 })
})

test('日志结束日包含完整的夏令时切换日', () => {
  const previous = process.env.TZ
  process.env.TZ = 'America/New_York'
  try {
    for (const [day, hours] of [['2026-03-08', 23], ['2026-11-01', 25]]) {
      const params = new URLSearchParams(auditPath(day, day).split('?')[1])
      assert.equal(Number(params.get('to')) - Number(params.get('from')), hours * 3600_000)
    }
  } finally {
    if (previous === undefined) delete process.env.TZ
    else process.env.TZ = previous
  }
})

test('单条和批量删除日志只提交选中编号，沿用管理会话和 CSRF', async t => {
  const api = (path, body) => request('/admin' + path, body, 'sample-csrf')
  const sent = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    assert.equal(url, '/api/admin/audit/delete')
    assert.equal(init.method, 'POST')
    assert.equal(init.credentials, 'same-origin')
    assert.equal(init.headers.get('X-CSRF-Token'), 'sample-csrf')
    sent.push(JSON.parse(init.body))
    return new Response(null, { status: 204 })
  })
  await deleteAudit(api, [3])
  await deleteAudit(api, [5, 8])
  assert.deepEqual(sent, [{ ids: [3] }, { ids: [5, 8] }])
})

test('空选、重复、越界日志编号不发请求，身份过期不自动重试', async t => {
  const api = t.mock.fn(async () => { throw new RequestError(401, '请登录') })
  for (const ids of [[], [2, 2], [0], [1.1], Array.from({ length: 201 }, (_, i) => i + 1)]) {
    await assert.rejects(deleteAudit(api, ids), { status: 400 })
  }
  assert.equal(api.mock.callCount(), 0)
  await assert.rejects(deleteAudit(api, [2]), { status: 401 })
  assert.equal(api.mock.callCount(), 1)
})

test('锁定和普通限流只显示服务端提示，不附加等待时长', async t => {
  const messages = ['管理员登录已锁定，请稍后再试', '操作过于频繁，请稍后再试']
  const fake = t.mock.method(globalThis, 'fetch')
  for (const error of messages) {
    fake.mock.mockImplementation(async () => Response.json({ error }, { status: 429 }))
    await assert.rejects(adminSession({ username: 'example', password: 'dummy' }),
      e => e.status === 429 && loginError(e) === error)
  }
  assert.equal(fetch.mock.callCount(), messages.length)
})

test('学号与兑换码仅经同源 POST 请求体发送，去除首尾空白并保留前导零和大小写', async t => {
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    assert.equal(url, '/api/claim')
    assert.equal(init.method, 'POST')
    assert.equal(init.mode, 'same-origin')
    assert.equal(init.referrerPolicy, 'same-origin')
    assert.equal(init.cache, 'no-store')
    assert.equal(init.redirect, 'error')
    assert.equal(init.headers.get('Content-Type'), 'application/json')
    assert.deepEqual(JSON.parse(init.body), { studentId: '00Ab01', code: 'example' })
    return Response.json({ username: 'example', password: 'sample' })
  })
  assert.deepEqual(await claimCredentials(' 00Ab01　', '　example '), { username: 'example', password: 'sample' })
  assert.equal(fetch.mock.callCount(), 1)
})

test('学号、兑换码缺失或错配的提示相同，不接受中间空格和不可见字符', async t => {
  t.mock.method(globalThis, 'fetch', async () => Response.json({ error: '错配' }, { status: 400 }))
  for (const [id, code] of [['', 'test'], ['01', ''], ['01', '   '], ['0 1', 'test'], ['01\u200B', 'test'], ['01', 'wrong']]) {
    await assert.rejects(claimCredentials(id, code), { status: 400, message: '无法领取，请检查学号和兑换码或联系组委会' })
  }
  assert.equal(fetch.mock.callCount(), 1)
  assert.ok(validStudentId('甲'.repeat(64)))
  assert.ok(!validStudentId('1'.repeat(65)))
})

test('参赛凭证保留原始账号密码、姓名、赛事、赛事群和考场，忽略其他字段', async t => {
  const pass = { username: ' 00account ', password: ' oO0 Il1 ', name: '李思齐', eventName: '程序设计竞赛', eventGroup: '001234567', room: '003' }
  t.mock.method(globalThis, 'fetch', async () => Response.json({ ...pass, code: 'not-for-display', studentId: '01', email: 'a@example.org' }))
  assert.deepEqual(await claimCredentials('01', 'example'), pass)
})

test('空考场、空赛事群或格式异常的附加信息不影响领取，也不触发二次请求', async t => {
  const pair = { username: 'account', password: 'sample' }
  t.mock.method(globalThis, 'fetch', async () => Response.json({ ...pair, name: {}, eventName: null, eventGroup: '  ', room: ' ' }))
  assert.deepEqual(await claimCredentials('01', 'example'), pair)
  assert.equal(fetch.mock.callCount(), 1)
})

test('领取响应为空、格式异常或连接中断时不显示凭据且不重试', async t => {
  const responses = [
    new Response(null, { status: 204 }), new Response('invalid-json'), Response.json(null),
    Response.json({ error: 'not-for-display' }), Response.json({ username: 'user' }),
    Response.json({ username: 1, password: 'sample' }), Response.json({ username: 'user', password: [] }),
    Response.json({ username: ' ', password: 'sample' }), Response.json({ username: 'user', password: '' }),
  ]
  const calls = responses.length + 1
  t.mock.method(globalThis, 'fetch', async () => {
    if (responses.length) return responses.shift()
    throw new Error('not-for-display')
  })
  for (let i = 0; i < calls; i++) {
    await assert.rejects(claimCredentials('01', 'example'), { status: 502, message: '无法确认领取结果，请联系组委会。' })
  }
  assert.equal(fetch.mock.callCount(), calls)
})

test('领取限流和服务器错误仅显示固定提示', async t => {
  for (const [status, message] of [[429, '请求过于频繁，请稍后再试。'], [500, '无法确认领取结果，请联系组委会。']]) {
    const stub = t.mock.method(globalThis, 'fetch', async () => Response.json({ error: 'not-for-display' }, { status }))
    await assert.rejects(claimCredentials('01', 'example'), { status, message })
    assert.equal(stub.mock.callCount(), 1)
    stub.mock.restore()
  }
})

test('八列 CSV 模板保留 UTF-8 BOM，仅前三列必填', () => {
  assert.equal(templateCsv, '\uFEFF姓名,学号,邮箱,账户,密码,类别,学院,考场号\r\n')
  assert.deepEqual(Object.keys(importFields).filter(key => requiredField(key)), ['name', 'studentId', 'email'])
})

test('名单预览与确认提交相同的原文件和覆盖选择，保留浏览器生成的 multipart 边界', async t => {
  const file = new File([templateCsv], 'example.csv')
  t.mock.method(globalThis, 'fetch', async (_, init) => {
    assert.equal(init.credentials, 'same-origin')
    assert.equal(init.headers.get('X-CSRF-Token'), 'example')
    assert.equal(init.headers.has('Content-Type'), false)
    assert.equal(init.body.get('file'), file)
    assert.deepEqual([...init.body.keys()], ['file', 'preview', 'overwrite'])
    return Response.json({ count: 2 })
  })
  for (const overwrite of [false, true]) {
    for (const preview of [true, false]) {
      const form = importForm(file, preview, overwrite)
      assert.equal(form.get('preview'), String(preview))
      assert.equal(form.get('overwrite'), String(overwrite))
      assert.deepEqual(await request('/admin/events/1/import', form, 'example'), { count: 2 })
    }
  }
})

const full = {
  name: '示例选手', studentId: '00123', email: 'sample@example.com',
  category: '校内', college: '示例学院', examRoom: '008',
}

test('编辑只提交变更的报名字段，支持清空选填项并保留学号和考场号前导零', () => {
  const legacy = profile({ email: full.email })
  assert.deepEqual(Object.keys(profileColumns).filter(key => requiredField(key, legacy)), ['email'])
  assert.deepEqual(profileChanges({ ...legacy, examRoom: '007' }, legacy), { examRoom: '007' })
  assert.deepEqual(profileChanges({ ...full, name: ' 示例选手 ' }, full), {})
  const edited = { ...full, name: ' 选手乙 ', studentId: '00012', examRoom: '003', college: '  ',
    id: 3, username: 'hidden', password: 'hidden', status: 'claimed' }
  assert.deepEqual(profileChanges(edited, full), { name: '选手乙', studentId: '00012', examRoom: '003', college: '' })
  assert.deepEqual(profileChanges({ ...full, studentId: ' 00123' }, full), {})
})

test('名单与预览只呈现六项资料，额外字段不可搜索或随名单导出', () => {
  const source = { ...full, username: 'hidden-account', password: 'hidden-value', id: 7, status: 'pending', claimedAt: null, hasAccount: true, hasPassword: true, credentialVersion: 2 }
  assert.deepEqual(Object.values(profileColumns), ['姓名', '学号', '邮箱', '类别', '学院', '考场号'])
  assert.deepEqual(profile(source), full)
  assert.deepEqual(participant(source), { ...full, id: 7, status: 'pending', claimedAt: null, hasAccount: true, hasPassword: true, credentialVersion: 2 })
  assert.deepEqual(filterRoster([source], { ...emptyFilters(), query: 'hidden' }), [])
  assert.equal(unclaimedCsv([source]), '\uFEFFemail\r\n"sample@example.com"\r\n')
})

test('任何可选资料缺失均补空值，旧库空学号记录仍能按邮箱搜索', () => {
  const fields = ['category', 'college', 'examRoom']
  for (let mask = 0; mask < 8; mask++) {
    const input = { ...full }
    fields.forEach((key, i) => { if (mask & (1 << i)) delete input[key] })
    const row = profile(input)
    for (const key of fields) assert.equal(row[key], input[key] ?? '')
  }
  const old = participant(people[0])
  assert.deepEqual(profile(old), { name: '', studentId: '', email: old.email, category: '', college: '', examRoom: '' })
  assert.deepEqual(filterOptions([old]).filter(option => option.missing).map(option => option.key),
    ['name', 'studentId', 'category', 'college', 'examRoom'])
  assert.deepEqual(filterRoster([old], { ...emptyFilters(), query: 'PENDING@' }), [old])
})

test('姓名、学号、邮箱、类别、学院、考场号可搜索，组合筛选保留编号前导零', () => {
  const first = participant({ ...people[0], ...full })
  const second = participant({ ...people[1], ...full, examRoom: '8' })
  const list = [first, second]
  for (const value of Object.values(full)) {
    assert.deepEqual(filterRoster([first], { ...emptyFilters(), query: ' ' + value.toUpperCase() + ' ' }), [first])
  }
  const filters = { ...emptyFilters(), query: '0012', status: 'pending', category: '校内', college: '示例学院', examRoom: '008' }
  assert.deepEqual(filterRoster(list, filters), [first])
  assert.deepEqual(filterRoster(list, { ...filters, examRoom: '8' }), [])
  assert.deepEqual(filterOptions(list).map(option => option.values.length), [1, 1, 1, 1, 1, 2])
})

test('全量名单六字段支持精确值与缺失值筛选，保留相似项和前导零的区别', () => {
  const first = participant({ ...full, id: 1, status: 'issued' })
  for (const key of Object.keys(profileColumns)) {
    const list = [first, { ...first, [key]: full[key] + '1' }, { ...first, [key]: '' }]
    const option = filterOptions(list).find(item => item.key === key)
    assert.ok(option.missing)
    assert.equal(option.values.length, 2)
    assert.deepEqual(filterRoster(list, { ...emptyFilters(), [key]: full[key] }), [first])
    assert.deepEqual(filterRoster(list, { ...emptyFilters(), [key]: null }), [list[2]])
  }
})

const queue = { id: 19, total: 10, queued: 6, sending: 1, processed: 2, cancelled: 1, paused: false }

test('300 人名单按全量计算选项、状态和全选范围，不包含筛选外人员', () => {
  const list = Array.from({ length: 300 }, (_, i) => participant({
    ...full, id: i + 1, studentId: '00' + i, email: i + '@example.com',
    name: i % 3 ? '甲' : '乙', status: i % 4 ? 'issued' : 'claimed',
  }))
  const state = mailState({ enabled: true, queue, rows: list.map(row => ({
    id: row.id, tokenId: row.id + 300, status: 'unsent', eligible: row.status === 'issued',
  })) })
  assert.equal(filterOptions(list).find(option => option.key === 'email').values.length, 300)
  assert.equal(mailCounts(state, list).unsent, 225)
  assert.equal(mailCounts(state, list).none, 75)
  assert.equal(filterRoster(list, { ...emptyFilters(), status: 'claimed', mail: 'none' }, state).length, 75)
  const matches = filterRoster(list, { ...emptyFilters(), name: '甲', status: 'unclaimed', mail: 'unsent' }, state)
  assert.equal(matches.length, 150)
  const ids = selectMatching(matches, true)
  assert.equal(ids.size, 150)
  assert.ok(ids.has(300) && !ids.has(1))
  assert.deepEqual(mailRequest(state, matches, 'send').body.ids, [...ids])
  assert.equal(selectMatching(matches, false).size, 0)
  const csv = unclaimedCsv(matches)
  assert.ok(csv.includes('"299@example.com"') && !csv.includes('"0@example.com"'))
})

test('通知页搜索及精确筛选只使用对应名单的可见字段，复制固定选手与条目编号', () => {
  const list = [1, 2].map(id => participant({ ...full, id, email: id + '@example.org', studentId: '00' + id }))
  assert.deepEqual(copySelection(list), { ids: [1, 2] })
  for (const [kind, label, detail] of [['promotion', '下一场赛事', '校决赛'], ['award', '奖项', '金奖']]) {
    const state = mailState({ kind, enabled: true, rows: list.map(({ id }) => ({
      id, entryId: 10 + id, status: id === 1 ? 'delivered' : 'unsent', detail: id === 1 ? detail : detail + 'A', sentDetail: '旧内容',
    })) })
    const options = filterOptions(list, state)
    assert.deepEqual(options.map(o => o.label), [label, '姓名', '学号', '邮箱'])
    assert.deepEqual(options.find(o => o.key === 'email').values, ['1@example.org', '2@example.org'])
    assert.deepEqual(filterRoster(list, { ...emptyFilters(), query: detail }, state), list)
    for (const query of ['旧内容', full.college, full.category]) {
      assert.deepEqual(filterRoster(list, { ...emptyFilters(), query }, state), [])
    }
    const exact = { ...emptyFilters(), detail, mail: 'delivered', email: '1@example.org' }
    const selected = filterRoster(list, exact, state)
    assert.deepEqual(selected, [list[0]])
    assert.deepEqual(filterRoster(list, { ...exact, email: '2@example.org' }, state), [])
    assert.deepEqual(copySelection(selected, state), { ids: [1], kind, entryIds: [11] })
  }
  const claim = mailState({ kind: 'claim', rows: [] })
  assert.deepEqual(filterOptions(list, claim).map(o => o.key), ['name', 'studentId', 'email'])
  assert.throws(() => copySelection(list, claim))
})

test('复制新建赛事与编辑赛事共用本地时间校验和转换', () => {
  const draft = { name: '决赛', startsAt: '2027-01-01T12:00', endsAt: '2027-01-01T15:00', eventGroup: '' }
  const saved = { ...draft, startsAt: new Date(draft.startsAt).toISOString(), endsAt: new Date(draft.endsAt).toISOString() }
  assert.deepEqual(contestPayload(draft), saved)
  assert.deepEqual(contestPayload({ ...draft, name: '复赛' }, saved), { name: '复赛' })
  assert.equal(contestPayload({ ...draft, endsAt: draft.startsAt }), undefined)
})

test('赛事发送间隔按场次保存整数秒，使用原有会话与 CSRF，异常值不提交', async t => {
  const api = (path, body) => request('/admin' + path, body, 'sample-csrf')
  const calls = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    assert.equal(init.method, 'POST')
    assert.equal(init.credentials, 'same-origin')
    assert.equal(init.headers.get('X-CSRF-Token'), 'sample-csrf')
    const body = JSON.parse(init.body)
    calls.push([url, body])
    return Response.json({ mailIntervalSeconds: body.seconds })
  })
  for (const value of ['', '3', NaN, Infinity, 0, -1, 1.1, 3601]) {
    assert.ok(!validInterval(value))
    await assert.rejects(saveInterval(api, 1, value))
  }
  for (const [id, seconds] of [[7, 1], [9, 3600], [7, 3]]) assert.equal(await saveInterval(api, id, seconds), seconds)
  assert.deepEqual(calls, [
    ['/api/admin/events/7/mail/interval', { seconds: 1 }],
    ['/api/admin/events/9/mail/interval', { seconds: 3600 }],
    ['/api/admin/events/7/mail/interval', { seconds: 3 }],
  ])
  await assert.rejects(saveInterval(async () => ({ mailIntervalSeconds: 2 }), 7, 3))
})

test('刷新邮件状态时读取当前场次最新发送间隔，未配置发信服务时仍能获取', () => {
  for (const mailIntervalSeconds of [3, 7, 1]) {
    const report = mailState({ enabled: false, rows: [], mailIntervalSeconds })
    assert.equal(report.mailIntervalSeconds, mailIntervalSeconds)
  }
})

test('本轮处理进度不将排队、发送中或取消计入已处理，任务未结束时不提前显示 100%', () => {
  assert.equal(processedPercent(queue), 20)
  assert.equal(processedPercent({ total: 0, processed: 0 }), 0)
  assert.equal(processedPercent({ total: 5000, processed: 4999 }), 99.9)
  assert.equal(processedPercent({ total: 5000, processed: 5000 }), 100)
})

test('队列暂停、继续和取消使用当前版本，取消必须核对人数且不可影响新任务', () => {
  const paused = { ...queue, paused: true, id: 20 }
  assert.deepEqual(queueRequest(queue, 'pause'), { queueId: 19 })
  assert.equal(queueRequest(queue, 'resume'), undefined)
  assert.deepEqual(queueRequest(paused, 'resume'), { queueId: 20 })
  assert.equal(queueRequest(paused, 'pause'), undefined)
  const cancel = { id: 19, count: 6, reviewed: true }
  assert.equal(queueRequest(queue, 'cancel'), undefined)
  assert.equal(queueRequest(queue, 'cancel', { ...cancel, reviewed: false }), undefined)
  assert.equal(queueRequest(paused, 'cancel', cancel), undefined)
  assert.equal(queueRequest({ ...queue, queued: 7 }, 'cancel', cancel), undefined)
  assert.deepEqual(queueRequest({ ...queue, queued: 4 }, 'cancel', cancel), { queueId: 19 })
  assert.deepEqual(queueRequest(paused, 'cancel', { ...cancel, id: 20 }), { queueId: 20 })
  for (const action of ['pause', 'resume', 'cancel']) {
    assert.equal(queueRequest({ ...queue, queued: 0 }, action, cancel), undefined)
  }
})

test('进度轮询携带现有会话且可中止', async t => {
  const path = '/events/4/mail/progress'
  const controller = new AbortController()
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    assert.equal(url, '/api/admin' + path)
    assert.equal(init.method, 'GET')
    assert.equal(init.credentials, 'same-origin')
    assert.equal(init.cache, 'no-store')
    assert.equal(init.signal, controller.signal)
    return Response.json(queue)
  })
  assert.deepEqual(await request('/admin' + path, undefined, 'sample', undefined, controller.signal), queue)
})

test('邮件投递快照没有变化时支持 204，无需解析正文或重复查询', async t => {
  const path = '/admin' + mailProgressPath(7, 'a/b+c=')
  assert.equal(path, '/admin/events/7/mail/progress?cursor=a%2Fb%2Bc%3D')
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    assert.equal(url, '/api' + path)
    assert.equal(init.method, 'GET')
    assert.equal(init.credentials, 'same-origin')
    assert.equal(init.cache, 'no-store')
    assert.equal(init.body, undefined)
    return new Response(null, { status: 204 })
  })
  assert.equal(await request(path), undefined)
  assert.equal(fetch.mock.callCount(), 1)
})

test('投递和进度共用轮询，发送结束后只等待回执，队列空闲时停止', () => {
  const state = mailState({ enabled: true, rows: [], cursor: 'check', queue, pendingChecks: false })
  assert.equal(state.cursor, 'check')
  assert.equal(mailPollDelay(state), 2500)
  assert.equal(mailPollDelay({ ...state, enabled: false }), 0)
  const paused = { ...state, queue: { ...queue, paused: true } }
  assert.equal(mailPollDelay(paused), 2500)
  assert.equal(mailPollDelay({ ...paused, queue: { ...paused.queue, sending: 0 } }), 12000)
  for (const total of [0, 10]) {
    const waiting = mailState({ enabled: true, pendingChecks: true, rows: [], queue: { ...queue, queued: 0, sending: 0, total } })
    assert.equal(mailPollDelay(waiting), 12000)
    assert.equal(mailPollDelay({ ...waiting, pendingChecks: false }), 0)
    assert.equal(mailPollDelay({ ...waiting, enabled: false }), 0)
  }
})

test('发码下载只接受成功的 CSV 响应', async t => {
  const download = () => request('/admin/events/1/issue', { ids: [1] }, 'example', 'csv')
  const fetchStub = t.mock.method(globalThis, 'fetch', async () => Response.json({}))
  await assert.rejects(download(), RequestError)
  fetchStub.mock.mockImplementation(async () => new Response(null, { status: 204 }))
  await assert.rejects(download(), RequestError)
  fetchStub.mock.mockImplementation(async () => new Response('email,code', { headers: { 'Content-Type': 'text/csv; charset=utf-8' } }))
  assert.equal(await (await download()).text(), 'email,code')
})

test('各状态分组只允许对应操作', () => {
  const permitted = action => people.filter(row => eligible({ ...row, studentId: '001' }, action)).map(row => row.status)
  assert.deepEqual(permitted('issue'), ['pending', 'revoked'])
  assert.deepEqual(permitted('generate'), ['pending', 'revoked'])
  assert.deepEqual(permitted('reissue'), ['issued'])
  assert.deepEqual(permitted('revoke'), ['issued'])
  assert.deepEqual(permitted('export'), ['issued'])
  assert.deepEqual(permitted('delete'), Object.keys(statuses))
  assert.deepEqual(permitted('student-id'), [])
})

const recipients = [12, 5].map(id => participant({ ...full, id, email: id + '@example.com', status: 'issued' }))
const deliveries = recipients.map(({ id }) => ({
  id, tokenId: id + 20, jobId: null, status: 'unsent', eligible: true, canRefresh: false, updatedAt: null,
}))

test('通知类型用于读取、发送、补发、查询和进度轮询，旧版账号路径保持不变', () => {
  for (const kind of ['claim', 'promotion', 'award']) {
    const suffix = kind === 'claim' ? '' : '?kind=' + kind
    assert.equal(mailPath(7, kind), '/events/7/mail' + suffix)
    for (const action of ['send', 'resend', 'refresh']) {
      assert.equal(mailPath(7, kind, action), '/events/7/mail/' + action + suffix)
    }
    if (kind !== 'claim') {
      for (const action of ['add', 'edit', 'remove']) assert.equal(mailPath(7, kind, action), '/events/7/mail/' + action + suffix)
    }
    const path = mailProgressPath(7, 'a+b/', kind)
    assert.equal(path, '/events/7/mail/progress' + suffix + (suffix ? '&' : '?') + 'cursor=a%2Bb%2F')
  }
  assert.throws(() => mailState({ kind: 'promotion', rows: [] }, 'award'))
  assert.throws(() => mailState({ rows: [] }, 'promotion'))
})

const entrants = recipients.map((r, i) => ({ ...r, status: i ? 'expired' : 'claimed', email: full.email }))
const results = [...deliveries].reverse().map(row => ({ ...row, tokenId: null, entryId: row.id + 100, detail: row.id + '等奖' }))

test('加入名单只提交名单资料，晋级目标统一填写，奖项按选手逐人填写', () => {
  const promotion = listRequest('promotion', entrants, 'add')
  assert.equal(mailSubmission(promotion), undefined)
  promotion.nextEventName = '  春季决赛　'
  assert.deepEqual(mailSubmission(promotion), { ids: [12, 5], nextEventName: '春季决赛' })
  const state = mailState({ kind: 'award', enabled: false, rows: [] })
  const award = listRequest('award', entrants, 'add', state)
  award.recipients[1].detail = '银奖'
  assert.equal(mailSubmission(award), undefined)
  award.recipients[0].detail = ' 金奖 '
  assert.deepEqual(mailSubmission(award), { ids: [12, 5], awards: ['金奖', '银奖'] })
  for (const rows of [[], [entrants[0], entrants[0]], [{ id: 0 }], Array.from({ length: 5001 }, (_, i) => ({ id: i + 1 }))]) {
    assert.equal(listRequest('award', rows, 'add'), undefined)
  }
  for (const text of ['', '　', '甲\u200B乙', '金\n奖', '奖'.repeat(129)]) assert.equal(validMailDetail(text), false)
  assert.equal(validMailDetail('🏆'.repeat(128)), true)
})

test('未配置邮件时可编辑和移出名单，禁止错用名单类型和版本', () => {
  const state = mailState({ kind: 'award', enabled: false, rows: results })
  assert.equal(listRequest('award', entrants, 'add', state), undefined)
  assert.equal(listRequest('award', entrants, 'edit', state), undefined)
  assert.equal(listRequest('promotion', entrants, 'remove', state), undefined)
  assert.equal(listRequest('award', entrants, 'remove'), undefined)
  assert.deepEqual(mailSubmission(listRequest('award', entrants, 'remove', state)), { ids: [12, 5], entryIds: [112, 105] })
  const [person] = entrants
  assert.deepEqual(mailSubmission(listRequest('award', [person], 'remove', state)), { ids: [12], entryIds: [112] })
  const award = listRequest('award', [person], 'edit', state)
  assert.equal(award.recipients[0].detail, '12等奖')
  award.recipients[0].detail = ' 一等奖 '
  assert.deepEqual(mailSubmission(award), { ids: [12], entryIds: [112], awards: ['一等奖'] })
  assert.equal(state.rows.get(12).detail, '12等奖')
  const other = mailState({ kind: 'promotion', enabled: false, rows: [{ ...results[1], detail: '复赛' }] })
  const promotion = listRequest('promotion', [person], 'edit', other)
  assert.equal(promotion.nextEventName, '复赛')
  promotion.nextEventName = '决赛'
  assert.deepEqual(mailSubmission(promotion), { ids: [12], entryIds: [112], nextEventName: '决赛' })
  state.rows.get(12).entryId = undefined
  assert.equal(listRequest('award', [person], 'edit', state), undefined)
  assert.equal(listRequest('award', entrants, 'remove', state), undefined)
})

test('晋级和获奖均可单人、批量移出已发记录，混选排队中或发送中的选手时整批拦截', () => {
  const [person] = entrants
  for (const kind of ['promotion', 'award']) {
    const state = mailState({ kind, enabled: true, rows: results })
    for (const status of Object.keys(mailStatuses)) {
      Object.assign(state.rows.get(person.id), { status, jobId: status === 'unsent' ? null : 42 })
      const allowed = !['queued', 'sending'].includes(status)
      assert.equal(canManageEntry(state, person), allowed)
      assert.equal(!!listRequest(kind, [person], 'edit', state), allowed)
      const single = listRequest(kind, [person], 'remove', state)
      const batch = listRequest(kind, entrants, 'remove', state)
      assert.equal(!!single, allowed)
      assert.equal(!!batch, allowed)
      if (allowed) {
        assert.deepEqual(mailSubmission(single), { ids: [12], entryIds: [112] })
        assert.deepEqual(mailSubmission(batch), { ids: [12, 5], entryIds: [112, 105] })
      }
    }
  }
  assert.equal(canManageEntry(mailState({ kind: 'claim', rows: results }), person), false)
})

test('名单发送只提交选手、名单和队列版本，资格与兑换码、领取截止和领取状态无关', () => {
  for (const kind of ['promotion', 'award']) {
    const state = mailState({ kind, enabled: true, templateId: '9007199254740993', queue, rows: results })
    assert.equal(state.templateId, '9007199254740993')
    assert.equal(mailCounts(state, entrants).unsent, 2)
    assert.deepEqual(filterRoster(entrants, { ...emptyFilters(), mail: 'unsent' }, state), entrants)
    for (const status of Object.keys(statuses)) assert.ok(canMail(state, { ...entrants[0], status }, 'send'))
    assert.equal(mailRequest({ ...state, enabled: false }, entrants, 'send'), undefined)
    assert.equal(mailRequest(state, [entrants[0], entrants[0]], 'send'), undefined)
    const plan = mailRequest(state, entrants, 'send')
    state.queue = { ...queue, id: 99 }
    state.rows.get(5).entryId = 888
    assert.deepEqual(mailSubmission(plan), { ids: [12, 5], entryIds: [112, 105], queueId: 19 })
    const before = mailState({ kind, enabled: true, queue, rows: results })
    assert.deepEqual(retainMailSelection(before, state, entrants, new Set([12, 5])), new Set([12]))
    state.rows.get(5).entryId = undefined
    assert.equal(mailRequest(state, entrants, 'send'), undefined)
    state.rows.get(5).entryId = 105
    state.rows.get(5).eligible = false
    assert.equal(mailRequest(state, entrants, 'send'), undefined)
  }
})

test('补发核对当前奖项和上次投递内容，确认和查询请求均不再传入奖项', () => {
  const rows = results.map(row => ({ ...row, status: 'accepted', jobId: row.id + 10, canRefresh: true, sentDetail: '优秀奖' }))
  const state = mailState({ kind: 'award', enabled: true, queue, rows })
  const plan = mailRequest(state, entrants, 'resend')
  assert.equal(mailSubmission(plan), undefined)
  assert.deepEqual(plan.recipients.map(r => r.detail), ['12等奖', '5等奖'])
  assert.equal(plan.recipients[1].sentDetail, '优秀奖')
  plan.reviewed = true
  assert.deepEqual(mailSubmission(plan), { ids: [12, 5], entryIds: [112, 105], jobIds: [22, 15], confirmResend: true })
  assert.deepEqual(mailSubmission(mailRequest(state, entrants, 'refresh')), { ids: [12, 5] })
})

test('同批晋级补发可有不同目标赛事，逐人核对后按保存的名单版本发送', () => {
  const rows = results.map(row => ({ ...row, status: 'failed', jobId: row.id + 10, detail: '复赛' }))
  const state = mailState({ kind: 'promotion', enabled: true, queue, rows })
  state.rows.get(12).detail = '决赛'
  const plan = mailRequest(state, entrants, 'resend')
  assert.deepEqual(plan.recipients.map(r => r.detail), ['决赛', '复赛'])
  plan.reviewed = true
  assert.deepEqual(mailSubmission(plan), { ids: [12, 5], entryIds: [112, 105], jobIds: [22, 15], confirmResend: true })
})

test('投递快照按选手编号刷新，只保留筛选范围内同一兑换码和同一任务的勾选', () => {
  const selected = new Set([12, 5])
  const queued = deliveries.map(row => ({ ...row, jobId: row.id + 80, status: 'queued' }))
  const previous = mailState({ enabled: true, queue, rows: queued })
  const rows = [{ ...queued[1], status: 'failed' }, { ...queued[0], status: 'accepted' }]
  const next = mailState({ enabled: true, queue, rows })
  assert.deepEqual(retainMailSelection(previous, next, recipients, selected), selected)
  assert.deepEqual(retainMailSelection(previous, next, recipients.slice(1), selected), new Set([5]))
  assert.equal(mailCounts(next, recipients).accepted, 1)
  assert.equal(mailCounts(next, recipients).failed, 1)
  for (const change of [{ jobId: 777 }, { tokenId: 888 }, { status: 'unsent', eligible: false }]) {
    const changed = mailState({ enabled: true, queue, rows: [rows[0], { ...rows[1], ...change }] })
    assert.deepEqual(retainMailSelection(previous, changed, recipients, selected), new Set([5]))
  }
  assert.deepEqual(selected, new Set([12, 5]))
})

test('首发、补发、查询分别按选手顺序冻结对应编号，不传邮箱或凭据', () => {
  const state = mailState({ enabled: true, queue, rows: [...deliveries].reverse().map(row => ({ ...row, code: 'hidden' })) })
  assert.equal(state.rows.get(12).code, undefined)
  const first = mailRequest(state, recipients, 'send')
  assert.deepEqual(first.body, { ids: [12, 5], tokenIds: [32, 25], queueId: 19 })
  state.queue = { ...queue, id: 20 }
  assert.equal(mailSubmission(first).queueId, 19)
  assert.equal(mailRequest(state, recipients, 'resend'), undefined)
  for (const row of state.rows.values()) {
    Object.assign(row, { status: 'accepted', tokenId: row.id + 40, jobId: row.id + 60, canRefresh: true })
  }
  assert.deepEqual(first.body.tokenIds, [32, 25])
  assert.equal(mailRequest(state, recipients, 'send'), undefined)
  assert.deepEqual(mailRequest(state, recipients, 'resend').body, { ids: [12, 5], jobIds: [72, 65] })
  assert.deepEqual(mailRequest(state, [recipients[1]], 'refresh').body, { ids: [5] })
})

test('单人和批量补发须逐次核对，首发和查询不附带补发确认', () => {
  const state = mailState({ enabled: true, queue: { id: 0 }, rows: deliveries })
  assert.deepEqual(mailSubmission(mailRequest(state, recipients, 'send')), { ids: [12, 5], tokenIds: [32, 25], queueId: 0 })
  for (const row of state.rows.values()) Object.assign(row, { status: 'accepted', jobId: row.id + 10, canRefresh: true })
  assert.deepEqual(mailSubmission(mailRequest(state, recipients, 'refresh')), { ids: [12, 5] })
  for (const people of [[recipients[0]], recipients]) {
    const plan = mailRequest(state, people, 'resend')
    assert.equal(mailSubmission(plan), undefined)
    plan.reviewed = true
    assert.deepEqual(mailSubmission(plan), { ...plan.body, confirmResend: true })
    assert.equal(mailSubmission(mailRequest(state, people, 'resend')), undefined)
    plan.reviewed = false
    assert.equal(mailSubmission(plan), undefined)
  }
})

test('未配置、不可发、非有效码、缺学号、空选、重复或混合状态时不能整批发送', () => {
  const state = mailState({ enabled: true, queue, rows: deliveries })
  for (const id of [null, -1, '0', 1.5]) {
    assert.equal(mailRequest({ ...state, queue: { id } }, recipients, 'send'), undefined)
  }
  for (const list of [[], [...recipients, recipients[0]], [{ ...recipients[0], studentId: '' }], [{ ...recipients[1], id: 20 }]]) {
    assert.equal(mailRequest(state, list, 'send'), undefined)
  }
  for (const status of Object.keys(statuses)) {
    assert.equal(canMail(state, { ...recipients[0], status }, 'send'), status === 'issued')
  }
  for (const patch of [{ tokenId: null }, { eligible: false }, { status: 'queued' }, { status: 'unknown', jobId: 1 }]) {
    const mixed = mailState({ enabled: true, queue, rows: [deliveries[0], { ...deliveries[1], ...patch }] })
    assert.equal(mailRequest(mixed, recipients, 'send'), undefined)
    assert.equal(mailRequest(mixed, recipients, 'resend'), undefined)
  }
  state.enabled = false
  assert.equal(mailRequest(state, recipients, 'send'), undefined)
  Object.assign(state.rows.get(12), { status: 'accepted', jobId: 1, canRefresh: true })
  for (const mode of ['refresh', 'resend']) assert.equal(canMail(state, recipients[0], mode), false)
})

test('已受理和已送达分开筛选，只有可补发状态且有任务编号才能补发', () => {
  const rows = deliveries.map((row, i) => ({ ...row, status: i ? 'accepted' : 'delivered', jobId: row.id }))
  const state = mailState({ enabled: true, rows })
  assert.deepEqual(mailCounts(state, recipients), { unsent: 0, accepted: 1, delivered: 1, failed: 0 })
  for (const [i, row] of rows.entries()) {
    assert.deepEqual(filterRoster(recipients, { ...emptyFilters(), mail: row.status }, state), [recipients[i]])
  }
  const first = state.rows.get(12)
  for (const status of Object.keys(mailStatuses)) {
    first.status = status
    assert.equal(canMail(state, recipients[0], 'resend'), ['accepted', 'delivered', 'failed', 'unknown', 'previous_address'].includes(status))
  }
  Object.assign(first, { status: 'unknown', jobId: null })
  assert.equal(canMail(state, recipients[0], 'resend'), false)
})

test('待发送计数和筛选不包括缺码或未获签发资格的选手', () => {
  const state = mailState({ enabled: true, rows: [deliveries[0], { ...deliveries[1], eligible: false }] })
  assert.equal(mailCounts(state, recipients).unsent, 1)
  assert.deepEqual(filterRoster(recipients, { ...emptyFilters(), mail: 'unsent' }, state), [recipients[0]])
})

test('仅未领取且缺学号的记录可补录，补录前禁止签发、换码或导出', () => {
  for (const row of people.map(participant)) {
    assert.equal(eligible(row, 'student-id'), row.status !== 'claimed')
    assert.equal(eligible(row, 'revoke'), row.status === 'issued')
    assert.ok(eligible(row, 'delete'))
    for (const op of ['issue', 'reissue', 'export']) assert.equal(eligible(row, op), false)
  }
})

test('编辑赛事按本地时间回填，只提交修改的字段，可保留精度或清空赛事群', () => {
  const previous = process.env.TZ
  process.env.TZ = 'America/New_York'
  try {
    const original = contestDraft({
      name: '春季赛', eventGroup: '007', startsAt: '2028-03-12T06:30:20.123Z', endsAt: '2028-03-12T07:30:00Z',
    })
    assert.equal(original.startsAt, '2028-03-12T01:30:20.123')
    assert.equal(original.endsAt, '2028-03-12T03:30')
    assert.deepEqual(contestChanges(original, original), {})
    assert.deepEqual(contestChanges({ ...original, name: '春季决赛' }, original), { name: '春季决赛' })
    assert.deepEqual(contestChanges({ ...original, eventGroup: '', endsAt: '2028-03-12T04:00' }, original),
      { eventGroup: '', endsAt: '2028-03-12T04:00' })
    assert.deepEqual(contestChanges(original), original)
  } finally {
    if (previous === undefined) delete process.env.TZ
    else process.env.TZ = previous
  }
})

test('赛事卡片按本次领取窗口状态显示，含开始时刻不含截止时刻', () => {
  const event = { startsAt: '2026-01-01T09:00:00+08:00', endsAt: '2026-01-01T10:00:00+08:00' }
  assert.equal(windowStatus(event, Date.parse(event.startsAt) - 1), '未开始')
  assert.equal(windowStatus(event, Date.parse(event.startsAt)), '领取中')
  assert.equal(windowStatus(event, Date.parse(event.endsAt)), '已截止')
})

test('名单工具栏只提供全体选中者均可执行的批量操作', () => {
  const ready = { ...people[0], studentId: '001' }
  const missing = { ...ready, studentId: '002', hasPassword: false }
  const issued = { ...people[1], studentId: '003' }
  assert.deepEqual(batchOperations([]), [])
  assert.deepEqual(batchOperations([ready]), ['generate', 'issue', 'delete'])
  assert.deepEqual(batchOperations([ready, missing]), ['generate', 'delete'])
  assert.deepEqual(batchOperations([ready, issued]), ['delete'])
  assert.deepEqual(batchOperations([issued]), ['export', 'reissue', 'revoke', 'delete'])
  assert.deepEqual(batchOperations([issued, { ...issued, studentId: '' }]), ['revoke', 'delete'])
  const many = Array.from({ length: 5001 }, (_, id) => ({ ...ready, id, studentId: String(id) }))
  assert.deepEqual(batchOperations(many), [])
  assert.deepEqual(batchOperations(many.slice(0, 5000)), ['generate', 'issue', 'delete'])
})

test('混合名单可按账号密码筛选，缺一项不能签发', () => {
  const list = ['empty', 'noPassword', 'noAccount', 'complete'].map((_, i) =>
    participant({ ...full, id: i, hasAccount: !!(i & 1), hasPassword: !!(i & 2), status: 'pending' }))
  for (const [i, credentials] of ['empty', 'noPassword', 'noAccount', 'complete'].entries()) {
    assert.deepEqual(filterRoster(list, { ...emptyFilters(), credentials }), [list[i]])
    assert.equal(eligible(list[i], 'issue'), i === 3)
  }
})

test('首签预览按编号关联相同邮箱，兼容引号、换行及 BOM', () => {
  const code = 'C' + 'a'.repeat(43)
  const email = 'test@example.com'
  const contents = '\uFEFFemail,code\r\n"' + email + '",' + code + '\r\n'
  const student = { id: 1, studentId: '003', email }
  const second = { id: 2, studentId: '004', email }
  assert.deepEqual(parseCodes(contents, [student]), [{ ...student, code }])
  const another = 'C' + 'y'.repeat(43)
  assert.deepEqual(parseCodes(contents + email + ',' + another, [student, second]), [{ ...student, code }, { ...second, code: another }])
  assert.throws(() => parseCodes(contents, [{ email: 'other@example.com' }]))
  assert.throws(() => parseCodes(contents.replace(code, 'bad'), [{ email }]))
  assert.throws(() => parseCodes(contents.replace('email,code', 'email,code,extra'), [{ email }]))
  assert.throws(() => parseCodes(contents + email + ',' + code, [{ email }, { email: 'other@example.com' }]))
})

test('空场次和有领取记录的统计均正确', () => {
  assert.deepEqual(summary([]), { total: 0, claimed: 0, remaining: 0, rate: '—' })
  assert.deepEqual(summary(people), { total: 5, claimed: 1, remaining: 4, rate: '20%' })
})

test('未领取名单只有邮箱，拒绝表格公式注入，保留 CSV 转义', () => {
  const csv = unclaimedCsv(people)
  assert.ok(csv.startsWith('\uFEFFemail\r\n'))
  assert.ok(!csv.includes('claimed@example.com'))
  assert.equal(csv.split('\r\n').length, 6)
  assert.ok(unclaimedCsv([{ ...people[0], email: '"a,b"@example.com' }]).includes('"""a,b""@example.com"'))
  for (const unsafe of ['=x', ' +x', '\r', '－x', '@x', '\t']) {
    assert.throws(() => unclaimedCsv([{ ...people[0], email: unsafe }]))
  }
})
