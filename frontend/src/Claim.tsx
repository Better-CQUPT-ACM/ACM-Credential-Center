import { useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import '@fontsource-variable/atkinson-hyperlegible-next'
import {
  Check,
  ChevronDown,
  CircleHelp,
  ClipboardPaste,
  Copy,
  Eye,
  EyeOff,
  IdCard,
  KeyRound,
  LoaderCircle,
  ShieldCheck,
} from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { claimCredentials, explain, type ContestPass } from './api'
import ThemeMenu from './ThemeMenu'
import { ClubBadge, ChongqingStamp, EnvelopePocket, RiverCity, Flight, Circuit } from './LetterArt'
import './claim.css'

const labels = { username: '比赛账号', password: '比赛密码', eventGroup: '赛事群' }
type CopyField = keyof typeof labels
const wish = (
  <p className="wish">
    愿你一发 <b>AC</b>，满载而归！
  </p>
)

function ClaimForm({
  onSuccess,
  busy,
  setBusy,
}: {
  onSuccess: (pass: ContestPass) => void
  busy: boolean
  setBusy: (value: boolean) => void
}) {
  const [studentId, setStudent] = useState('')
  const [code, setCode] = useState('')
  const [visible, setVisible] = useState(false)
  const [error, setError] = useState('')
  const hasSpace = /\s/u.test(code)
  const input = useRef<HTMLInputElement | HTMLTextAreaElement | null>(null)
  function toggle() {
    const field = input.current!
    const focused = document.activeElement === field
    const { selectionStart, selectionEnd } = field
    flushSync(() => setVisible(!visible))
    if (focused) {
      input.current?.focus({ preventScroll: true })
      input.current?.setSelectionRange(selectionStart, selectionEnd)
    }
  }
  function change(text: string) {
    setCode(text.replace(/\r\n?|\n/g, ' '))
    setError('')
  }
  async function paste() {
    const field = input.current
    const text = await navigator.clipboard?.readText?.().catch(() => undefined)
    if (!field || field !== input.current || field.disabled || field.value !== code) return
    if (text == null) setError('无法访问剪贴板，请手动粘贴兑换码。')
    else if (!text.trim()) setError('剪贴板里没有文字，请先复制邮件中的兑换码。')
    else change(text)
    field.focus()
  }
  async function claim() {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      onSuccess(await claimCredentials(studentId, code))
    } catch (e) {
      setError(explain(e))
    } finally {
      setBusy(false)
    }
  }
  const props = {
    id: 'code',
    value: code,
    required: true,
    disabled: busy,
    autoComplete: 'off',
    spellCheck: false,
    autoCapitalize: 'none',
    placeholder: '输入邮件兑换码',
    autoCorrect: 'off',
    enterKeyHint: 'go' as const,
    'aria-describedby': hasSpace ? 'code-space' : undefined,
    ref: (el: typeof input.current) => {
      input.current = el
    },
    onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => change(e.target.value),
    onKeyDown: (e: React.KeyboardEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
        e.preventDefault()
        e.currentTarget.form?.requestSubmit()
      }
    },
  }
  return (
    <form
      id="claim-form"
      className="letter-body"
      autoComplete="off"
      method="post"
      onSubmit={(e) => {
        e.preventDefault()
        void claim()
      }}
    >
      <div className="field">
        <Label htmlFor="student-id">学号</Label>
        <div className="control">
          <IdCard />
          <Input
            id="student-id"
            value={studentId}
            required
            autoComplete="off"
            disabled={busy}
            placeholder="输入报名学号"
            autoCapitalize="none"
            spellCheck={false}
            onChange={(e) => {
              setStudent(e.target.value)
              setError('')
            }}
          />
        </div>
      </div>
      <div className="field">
        <Label htmlFor="code">兑换码</Label>
        <div className="control code-control">
          <KeyRound />
          {visible ? (
            <>
              <span className="code-size" aria-hidden="true">
                {code}
              </span>
              <textarea {...props} rows={1} />
            </>
          ) : (
            <Input {...props} type="password" />
          )}
          <div className="code-actions">
            <Button
              type="button"
              variant="ghost"
              className="ghost"
              disabled={busy}
              aria-label={visible ? '隐藏兑换码' : '显示兑换码'}
              onMouseDown={(e) => e.preventDefault()}
              onClick={toggle}
            >
              {visible ? <EyeOff /> : <Eye />}
            </Button>
            <Button
              type="button"
              variant="ghost"
              className="ghost"
              disabled={busy}
              aria-label="粘贴兑换码"
              onClick={paste}
            >
              <ClipboardPaste />
              <span>粘贴</span>
            </Button>
          </div>
        </div>
        {hasSpace && (
          <small id="code-space" role="status">
            兑换码包含空格，请核对。
          </small>
        )}
      </div>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </form>
  )
}

function Pass({ pass }: { pass: ContestPass }) {
  const [show, setShow] = useState(true)
  const [copied, setCopied] = useState<CopyField>()
  const [error, setError] = useState('')
  async function copy(field: CopyField) {
    setError('')
    setCopied(undefined)
    try {
      await navigator.clipboard.writeText(pass[field]!)
      setCopied(field)
    } catch {
      setError(
        field === 'password' && !show ? '无法复制，请点眼睛图标显示密码后手动复制。' : '无法复制，请选中文字手动复制。',
      )
    }
  }
  return (
    <div className="result">
      <p className="salutation">{pass.name && pass.name + '同学，'}见信好！</p>
      <div className="pass">
        {(Object.keys(labels) as CopyField[]).map(
          (field) =>
            pass[field] && (
              <div className="pass-row" key={field}>
                <div className="pass-field">
                  <span className="pass-label">{labels[field]}</span>
                  {field !== 'password' || show ? (
                    <code className={field} dir="ltr">
                      {pass[field]}
                    </code>
                  ) : (
                    <span className="masked" aria-label="密码已隐藏">
                      ••••••••
                    </span>
                  )}
                </div>
                <div className="actions">
                  {field === 'password' && (
                    <Button
                      variant="ghost"
                      className="ghost"
                      aria-label={show ? '隐藏密码' : '显示密码'}
                      onClick={() => {
                        setShow(!show)
                        setError('')
                      }}
                    >
                      {show ? <EyeOff /> : <Eye />}
                    </Button>
                  )}
                  <Button
                    variant="ghost"
                    className="ghost copy"
                    aria-label={'复制' + labels[field]}
                    onClick={() => copy(field)}
                  >
                    {copied === field ? <Check /> : <Copy />}
                    <span>{copied === field ? '已复制' : '复制'}</span>
                  </Button>
                </div>
              </div>
            ),
        )}
        {pass.room && (
          <div className="pass-row">
            <span className="pass-label">考场号</span>
            <b>{pass.room}</b>
          </div>
        )}
        <div className="char-guide" role="group" aria-label="易混淆字符对照">
          <span>
            小写<b>o</b>
          </span>
          <span>
            大写<b>O</b>
          </span>
          <span>
            数字<b>0</b>
          </span>
        </div>
      </div>
      <span className="sr-only" role="status">
        {copied ? '已复制' + labels[copied] : ''}
      </span>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <p className="safety">
        <ShieldCheck />
        {copied === 'password' ? '已复制密码，用完请清空剪贴板。' : '离开后无法再次查看，请及时保存。'}
      </p>
      <footer className="signature">
        {wish}
        <p>重邮 ACM 协会</p>
      </footer>
    </div>
  )
}

export default function Claim() {
  const [pass, setPass] = useState<ContestPass>()
  const [busy, setBusy] = useState(false)
  const [saved, setSaved] = useState(false)
  function display(value?: ContestPass) {
    flushSync(() => {
      setPass(value)
      setSaved(false)
    })
    document.getElementById(value ? 'claim-title' : 'student-id')?.focus()
  }
  return (
    <main className="post-office">
      <RiverCity />
      <div className="letterhead">
        <div className="brand">
          <ClubBadge />
          CQUPT ACM
        </div>
        <ThemeMenu />
      </div>
      <section className={'delivery' + (pass ? ' opened' : '')} aria-labelledby="claim-title">
        <Flight opened={!!pass} />
        <div className="envelope">
          <article className="paper">
            <header className="paper-heading">
              <div className="kicker" lang="en">
                {pass ? 'CQUPT ACM' : 'PROBLEM 0'}
              </div>
              <h1 id="claim-title" tabIndex={-1}>
                {pass ? (
                  <>
                    <span className="sr-only">领取成功，</span>
                    {pass.eventName || '参赛凭证'}
                  </>
                ) : (
                  '领取比赛账号'
                )}
              </h1>
              {pass ? (
                <div className="accepted" lang="en">
                  <b>AC</b>Accepted
                </div>
              ) : (
                <>
                  {wish}
                  <ChongqingStamp />
                </>
              )}
            </header>
            {pass ? (
              <Pass pass={pass} />
            ) : (
              <>
                <ClaimForm busy={busy} setBusy={setBusy} onSuccess={display} />
                <p className="safety">
                  <ShieldCheck />
                  兑换码仅限使用一次，请勿转发。
                </p>
              </>
            )}
          </article>
          {pass && <Circuit />}
          <EnvelopePocket opened={!!pass} />
          {!pass && (
            <button className="seal-target" type="submit" form="claim-form" aria-labelledby="seal-hint" disabled={busy}>
              <span id="seal-hint" aria-live="polite">
                {busy ? (
                  <>
                    Judging…
                    <LoaderCircle className="judging" />
                  </>
                ) : (
                  <>
                    点击印章拆信
                    <ChevronDown />
                  </>
                )}
              </span>
            </button>
          )}
        </div>
        <div className="afterword">
          {!pass ? (
            <details>
              <summary>
                <CircleHelp />
                没收到兑换码？
                <ChevronDown />
              </summary>
              <p>请检查垃圾邮件，或联系组委会补发。</p>
            </details>
          ) : (
            <div className="save-check">
              <Label>
                <Checkbox checked={saved} onCheckedChange={(v) => setSaved(v === true)} />
                我已保存账号和密码
              </Label>
              <Button className="primary" disabled={!saved} onClick={() => display()}>
                清除信息
              </Button>
            </div>
          )}
        </div>
      </section>
    </main>
  )
}
