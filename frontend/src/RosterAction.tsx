import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { RequestError, validStudentId } from './api'
import {
  CodeFileError,
  credentialState,
  download,
  operations,
  parseCodes,
  type Participant,
  type Operation,
} from './roster'
import { Actions, Feedback, Modal, type PanelProps, useTask } from './shared'

type Props = PanelProps & { people: Participant[] }
function useTransferSignal() {
  const [controller] = useState(() => new AbortController())
  useEffect(() => () => controller.abort(), [controller])
  return controller.signal
}

export function CredentialExport({ contest, api, close, complete, people, rows }: Props & { rows: Participant[] }) {
  const [all, setAll] = useState(!people.length)
  const scope = all ? rows : people
  const ready = scope.filter((row) => credentialState(row) === 'complete')
  const { busy, error, run } = useTask()
  const signal = useTransferSignal()
  function submit() {
    void run(async () => {
      const body = all ? { all: true } : { ids: people.map((row) => row.id) }
      const file = await api<Blob>('/events/' + contest.id + '/credentials/export', body, 'xlsx', signal)
      if (signal.aborted) return
      download(file, 'credentials-' + contest.id + '.xlsx')
      complete('已导出账号密码，请妥善保管文件。')
    })
  }
  return (
    <Modal title="导出账号密码" busy={busy} close={close}>
      <p>{contest.name}</p>
      <div className="row">
        <Button disabled={busy || !people.length} variant={all ? 'outline' : 'default'} onClick={() => setAll(false)}>
          已选 {people.length} 人
        </Button>
        <Button disabled={busy} variant={all ? 'default' : 'outline'} onClick={() => setAll(true)}>
          全场 {rows.length} 人
        </Button>
      </div>
      <p>
        可导出 {ready.length} 人，含已领取 {ready.filter((p) => p.status === 'claimed').length} 人。跳过账号密码不全的{' '}
        {scope.length - ready.length} 人。
      </p>
      <p className="error">文件包含姓名、学号、邮箱、账号和明文密码。请妥善保管，用完及时删除。</p>
      <Feedback error={error} />
      <Actions busy={busy} close={close} disabled={!ready.length} onConfirm={submit}>
        确认导出 XLSX
      </Actions>
    </Modal>
  )
}

export function RosterAction({
  mode,
  people,
  contest,
  api,
  close,
  complete,
}: Props & { mode: Exclude<Operation, 'generate'> }) {
  const titles = {
    issue: '签发兑换码',
    export: '导出原兑换码',
    reissue: '更换兑换码',
    revoke: '撤销兑换码',
    delete: '删除选手',
    'student-id': '补录学号',
  }
  const hints = {
    issue: '兑换码仅显示一次，之后仅可导出。',
    export: '下载原码 CSV，原码继续有效。',
    reissue: '原码立即失效。新码仅显示一次，之后仅可导出。',
    revoke: '原码立即失效，选手资料保留。',
    delete: '选手和凭据将永久删除，未领取的码立即失效。已领账号和密码无法收回。',
    'student-id': '请核对学号，选手将使用补录的学号和原有效码领取。',
  }
  const { busy, error, setError, run } = useTask()
  const [studentId, setStudentId] = useState('')
  const [result, setResult] = useState<{ file: Blob; codes: ReturnType<typeof parseCodes> }>()
  const [copied, setCopied] = useState<number>()
  const signal = useTransferSignal()
  const count = people.length
  const filename = 'codes-' + contest.id + '.csv'
  async function copy(id: number, code: string) {
    setError('')
    try {
      await navigator.clipboard.writeText(code)
      setCopied(id)
    } catch {
      setError('无法访问剪贴板，请手动复制。')
    }
  }
  function confirm() {
    const path = '/events/' + contest.id + '/' + mode
    void run(
      async () => {
        if (mode === 'student-id') {
          if (!validStudentId(studentId.trim())) return setError('学号须为 1 至 64 个字符，不能包含空格或隐藏字符。')
          await api(path, { id: people[0].id, studentId: studentId.trim() })
          return complete('学号已补录。')
        }
        const body = { ids: people.map((p) => p.id) }
        if (mode === 'delete' || mode === 'revoke') {
          await api(path, body)
          return complete(mode === 'delete' ? '已删除 ' + count + ' 位选手。' : '已撤销 ' + count + ' 个兑换码。')
        }
        const file = await api<Blob>(path, body, 'csv', signal)
        if (signal.aborted) return
        if (mode === 'export') {
          download(file, filename)
          return complete('已导出 ' + count + ' 个兑换码。')
        }
        const csv = await file.text()
        if (!signal.aborted) setResult({ file, codes: parseCodes(csv, people) })
      },
      (e) => {
        if (signal.aborted) return ''
        if ((mode === 'issue' || mode === 'reissue') && (!(e instanceof RequestError) || e.status >= 500)) {
          const reason = e instanceof CodeFileError ? e.message : '无法确认签发结果'
          complete(reason + '，请核对刷新后的名单，选择已签发的选手重新导出。')
          return ''
        }
        return e instanceof RequestError ? e.message : '无法确认操作结果，请关闭窗口并刷新名单核对状态。'
      },
    )
  }
  if (result) {
    const clear = () => complete('已签发 ' + count + ' 个兑换码。')
    return (
      <Modal title="兑换码已签发" busy={false} close={clear} className="sm:max-w-2xl">
        <p>共 {count} 个，关闭后仅可导出有效码。</p>
        <ul className="max-h-[50dvh] divide-y overflow-auto">
          {result.codes.map((row) => (
            <li key={row.id} className="py-2">
              <p>
                {row.studentId} · {row.email}
              </p>
              <div className="row spread">
                <code>{row.code}</code>
                <Button
                  variant="ghost"
                  aria-label={'复制 ' + row.studentId + ' 的兑换码'}
                  onClick={() => copy(row.id, row.code)}
                >
                  {copied === row.id ? '已复制' : '复制'}
                </Button>
              </div>
            </li>
          ))}
        </ul>
        <Feedback error={error} />
        <Actions busy={false} close={clear} cancel="关闭并清除" onConfirm={() => download(result.file, filename)}>
          导出 CSV
        </Actions>
      </Modal>
    )
  }
  return (
    <Modal title={titles[mode]} busy={busy} close={close}>
      <p>
        赛事「{contest.name}」 ·{' '}
        {count === 1 ? [people[0].studentId, people[0].email].filter(Boolean).join(' · ') : '已选 ' + count + ' 位选手'}
      </p>
      {mode === 'student-id' && (
        <label className="field">
          学号
          <Input
            autoComplete="off"
            spellCheck={false}
            disabled={busy}
            value={studentId}
            onChange={(e) => setStudentId(e.target.value)}
          />
        </label>
      )}
      <p className={['delete', 'reissue', 'student-id'].includes(mode) ? 'error' : ''}>{hints[mode]}</p>
      <Feedback error={error} />
      <Actions
        busy={busy}
        close={close}
        danger={mode === 'delete'}
        disabled={mode === 'student-id' && !studentId}
        onConfirm={confirm}
      >
        {mode === 'student-id' ? '确认补录' : '确认' + operations[mode]}
      </Actions>
    </Modal>
  )
}
