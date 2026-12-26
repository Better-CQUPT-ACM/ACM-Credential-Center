import { useState } from 'react'
import { Download, Upload } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RequestError, validStudentId } from './api'
import { hasPasswordSpace, passwordSpaceNotice } from './passwordSpaces'
import {
  download,
  importFields,
  importForm,
  importHeader,
  profile,
  profileChanges,
  requiredField,
  templateCsv,
  type Participant,
  type Profile,
} from './roster'
import { Actions, Feedback, keys, Modal, Status, useTask, type PanelProps } from './shared'
import { ProfileTable } from './RosterTable'

interface ImportResult {
  count: number
  added: number
  updated: number
  unchanged: number
  emailChanges: number
  rows?: Profile[]
}
function summary(r: ImportResult) {
  return `新增 ${r.added} 人，更新 ${r.updated} 人，未变 ${r.unchanged} 人`
}

export default function Enrollment({
  person,
  mode,
  contest,
  api,
  close,
  complete,
}: PanelProps & { mode: 'file' | 'single'; person?: Participant }) {
  const [file, setFile] = useState<File>()
  const [preview, setPreview] = useState<ImportResult>()
  const [overwrite, setOverwrite] = useState(false)
  const [draft, setDraft] = useState(() => profile(person ?? {}))
  const [space, warn] = useState('')
  const { busy, error, setError, run } = useTask()
  const changes = person ? profileChanges(draft, person) : undefined
  const title = person ? '编辑选手' : mode === 'single' ? '添加选手' : '从文件导入'
  const base = '/events/' + contest.id
  function reset() {
    setPreview(undefined)
    warn('')
    setError('')
  }
  function pick(files?: FileList | null) {
    if (busy) return
    reset()
    setFile(undefined)
    if (!files?.length) return
    const first = files[0]
    if (files.length !== 1 || !/\.(csv|xlsx)$/i.test(first.name) || !first.size || first.size > 5 * 1024 * 1024)
      return setError('请选择一个非空的 CSV 或 XLSX 文件，大小不超过 5 MiB。')
    setFile(first)
  }
  async function submit(form: HTMLFormElement) {
    if (person && changes) {
      if (changes.studentId !== undefined && !validStudentId(changes.studentId))
        return setError('学号须为 1 至 64 个字符，不能包含空格或隐藏字符。')
      await api(base + '/participants/edit', { id: person.id, ...changes })
      complete('选手信息已保存。')
    } else if (mode === 'single') {
      const data = Object.fromEntries(new FormData(form))
      form.querySelectorAll<HTMLInputElement>('input[type=password]').forEach((el) => {
        el.value = ''
      })
      warn('')
      await api(base + '/participants', data)
      complete('已添加 1 位选手。')
    } else if (file) {
      const result = await api<ImportResult>(base + '/import', importForm(file, !preview, overwrite))
      if (preview) complete('导入完成，' + summary(result) + '。')
      else {
        setPreview({ ...result, rows: result.rows?.map(profile) })
        if (result.added) warn(await passwordSpaceNotice(file))
      }
    }
  }
  return (
    <Modal title={title} busy={busy} close={close} className={preview ? 'sm:max-w-5xl' : 'sm:max-w-xl'}>
      <form
        className="stack"
        autoComplete="off"
        onSubmit={(e) => {
          e.preventDefault()
          const form = e.currentTarget
          void run(
            () => submit(form),
            (err) => (err instanceof RequestError ? err.message : '连接中断，请刷新名单核对结果，再决定是否重试。'),
          )
        }}
      >
        {mode === 'single' ? (
          <>
            <p className="muted">{contest.name}</p>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              {keys(importFields).map((key) => {
                const required = requiredField(key, person)
                const label = (
                  <span>
                    {importFields[key]}
                    {!required && <small className="muted">（选填）</small>}
                  </span>
                )
                if (key === 'username' || key === 'password')
                  return person ? null : (
                    <label key={key} className="field">
                      {label}
                      <Input
                        type="password"
                        name={key}
                        disabled={busy}
                        autoComplete={key === 'password' ? 'new-password' : 'off'}
                        onChange={(e) => {
                          if (key === 'password') warn(hasPasswordSpace(e.target.value) ? '密码包含空格，请核对。' : '')
                        }}
                      />
                    </label>
                  )
                return (
                  <label key={key} className="field">
                    {label}
                    <Input
                      name={key}
                      value={draft[key]}
                      required={required}
                      disabled={busy}
                      spellCheck={false}
                      autoCapitalize="none"
                      type={key === 'email' ? 'email' : 'text'}
                      onChange={(e) => setDraft({ ...draft, [key]: e.target.value })}
                    />
                  </label>
                )
              })}
            </div>
            {person && <p className="muted">比赛账号、密码和领取状态保持不变。</p>}
            {changes?.studentId && person?.status === 'issued' && <p>选手需使用新学号和原兑换码领取。</p>}
          </>
        ) : (
          <>
            <div className="row spread">
              <b>导入到「{contest.name}」</b>
              {preview && <Status>共 {preview.count} 人</Status>}
            </div>
            <label
              className="relative flex flex-col items-center gap-2 rounded-lg border border-dashed border-input bg-muted/40 px-4 py-6 text-center hover:bg-muted focus-within:ring-2"
              onDragOver={(e) => e.preventDefault()}
              onDrop={(e) => {
                e.preventDefault()
                pick(e.dataTransfer.files)
              }}
            >
              <Upload className="size-6" />
              <b>{file ? file.name : '选择文件或拖入名单'}</b>
              <span className="muted">
                {file
                  ? Math.ceil(file.size / 1024) + ' KiB · 点击可更换文件'
                  : 'UTF-8 CSV 或单工作表 XLSX，最多 5 MiB、5000 人'}
              </span>
              <input
                className="absolute inset-0 size-full cursor-pointer opacity-0"
                type="file"
                accept=".csv,.xlsx"
                aria-label="选择名单文件"
                disabled={busy}
                onChange={(e) => {
                  pick(e.target.files)
                  e.target.value = ''
                }}
              />
            </label>
            <div className="stack gap-2">
              <Label>
                <Checkbox
                  checked={overwrite}
                  disabled={busy}
                  onCheckedChange={(v) => {
                    setOverwrite(v === true)
                    reset()
                  }}
                />
                覆盖本场同学号选手的报名资料
              </Label>
              <p className="muted">
                {overwrite
                  ? '只更新非空的姓名、邮箱、类别、学院和考场号。保留原账号、密码、兑换码和领取记录。'
                  : '只新增选手。如果本场已有相同学号，整批不会导入。'}
              </p>
            </div>
            {!preview ? (
              <div className="stack gap-2">
                <div className="row spread">
                  <b>导入表头</b>
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() =>
                      download(new Blob([templateCsv], { type: 'text/csv;charset=utf-8' }), '选手导入模板.csv')
                    }
                  >
                    <Download />
                    下载 CSV 模板
                  </Button>
                </div>
                <code className="note">{importHeader}</code>
                <p className="muted">
                  新增选手须填写姓名、学号和邮箱。{overwrite && '只更新考场时，可仅提供学号和考场号。'}
                </p>
              </div>
            ) : (
              <>
                <div className="row spread" role="status">
                  <b>{summary(preview)}</b>
                  <span className="muted">导入后的前 {preview.rows?.length} 行</span>
                </div>
                {preview.rows && <ProfileTable rows={preview.rows} />}
              </>
            )}
          </>
        )}
        {space && (
          <p className="muted" role="status">
            {space}
          </p>
        )}
        {(changes?.email || !!preview?.emailChanges) && (
          <p className="note">
            {!!preview?.emailChanges && <b>将修改 {preview.emailChanges} 人的邮箱。</b>}
            排队中的邮件将使用新邮箱，保存不会自动补发。若原码已误发，请换码后再发送。
          </p>
        )}
        <Feedback error={error} />
        <Actions close={close} busy={busy} disabled={changes ? !Object.keys(changes).length : mode === 'file' && !file}>
          {person
            ? '保存修改'
            : mode === 'single'
              ? '确认添加'
              : !preview
                ? '校验并预览'
                : preview.updated
                  ? '确认导入并覆盖'
                  : '确认导入'}
        </Actions>
      </form>
    </Modal>
  )
}
