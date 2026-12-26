import { useEffect, useState } from 'react'
import { Award, KeyRound, Trophy } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card } from '@/components/ui/card'
import type { AdminApi } from './api'
import { mailKinds, type MailKind } from './mail'
import { Feedback, keys, Status, useTask } from './shared'

type IDs = Record<MailKind, string>
type Settings = IDs & { version: number; serviceReady: boolean }
const icons = { claim: KeyRound, promotion: Trophy, award: Award }
const kinds = keys(mailKinds)
function invalid(value: string) {
  return !!value && (!/^[0-9]{1,20}$/.test(value) || BigInt(value) === 0n || BigInt(value) > 18446744073709551615n)
}

export default function MailTemplates({ api }: { api: AdminApi }) {
  const [saved, setSaved] = useState<Settings>()
  const [ids, setIds] = useState<IDs>({ claim: '', promotion: '', award: '' })
  const [notice, setNotice] = useState('')
  const { busy, error, run } = useTask()
  function update(save = false) {
    void run(async () => {
      setNotice('')
      const data = await api<Settings>('/mail/templates', save ? { version: saved!.version, ...ids } : undefined)
      setSaved(data)
      setIds({ claim: data.claim, promotion: data.promotion, award: data.award })
      if (save) setNotice('模板 ID 已保存。')
    })
  }
  useEffect(() => update(), [api])
  return (
    <Card className="panel w-full max-w-3xl self-center">
      <h1>模板管理</h1>
      <p className="muted">所有赛事共用。填写腾讯云 SES 审核通过的模板 ID，留空会暂停该类邮件，名单仍可编辑。</p>
      <Feedback error={error} />
      {error && (
        <Button variant="outline" disabled={busy} onClick={() => update()}>
          重新加载
        </Button>
      )}
      {saved ? (
        <form
          className="stack"
          onSubmit={(e) => {
            e.preventDefault()
            update(true)
          }}
          onChange={() => setNotice('')}
        >
          {!saved.serviceReady && (
            <p className="note">服务器尚未配置有效的 SES 发信凭据和发信地址。可以先保存模板 ID。</p>
          )}
          {kinds.map((k) => {
            const Icon = icons[k]
            const changed = ids[k] !== saved[k]
            return (
              <div key={k} className="grid items-center gap-3 border-t pt-4 sm:grid-cols-2">
                <div className="row">
                  <Icon />
                  <b>{mailKinds[k]}</b>
                  <Status good={!!saved[k] && saved.serviceReady && !changed}>
                    {changed ? '待保存' : !saved[k] ? '未配置' : saved.serviceReady ? '已配置' : '已保存'}
                  </Status>
                </div>
                <div>
                  <Input
                    value={ids[k]}
                    onChange={(e) => setIds({ ...ids, [k]: e.target.value.trim() })}
                    aria-label={mailKinds[k] + '模板 ID'}
                    inputMode="numeric"
                    autoComplete="off"
                    placeholder="填写模板 ID"
                    disabled={busy}
                    aria-invalid={invalid(ids[k])}
                  />
                  {invalid(ids[k]) && <small className="error">请填写有效的正整数 ID 或留空。</small>}
                </div>
              </div>
            )
          })}
          <div className="row end border-t pt-4">
            <Feedback notice={notice} />
            <Button disabled={busy || !kinds.some((k) => ids[k] !== saved[k]) || kinds.some((k) => invalid(ids[k]))}>
              {busy ? '处理中…' : '保存模板'}
            </Button>
          </div>
        </form>
      ) : (
        busy && <p>正在读取模板…</p>
      )}
    </Card>
  )
}
