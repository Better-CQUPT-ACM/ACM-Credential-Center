import { useState, useRef } from 'react'
import { GripVertical, Plus, RefreshCw, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Checkbox } from '@/components/ui/checkbox'
import { RequestError, validStudentId } from './api'
import {
  blockTypes,
  example,
  generationPlan,
  generatorDraft,
  lengths,
  moveBlock,
  patternError,
  patternExample,
  separators,
  type BlockType,
} from './generator'
import { useTask, Actions, Feedback, Modal, keys, type PanelProps } from './shared'
import type { Participant } from './roster'

const examples = [
  { account: 'q8tk2mr7dx3kp7a2sf6n', password: 'Q7v#H3mTr8!wxE4sKp9&' },
  { account: '7myq2nsk8a6pj2y93zvw', password: 'Yw6@kMN5$bv3Qx9Wen7!' },
  { account: 'b2g4mjra63nks27cfx6d', password: 'Zy4!W9fks8Q%p7Bt6aEm' },
]

const fields = { account: '账号', password: '密码' }
const initial: BlockType[] = ['word', 'symbol', 'digits', 'cap']

export default function CredentialGenerator({
  people,
  contest,
  api,
  close,
  complete,
}: PanelProps & { people: Participant[] }) {
  const { busy, error, setError, run } = useTask()
  const [review, setReview] = useState(false)
  const [uncertain, setUncertain] = useState(false)
  const [draft, setDraft] = useState(generatorDraft)
  const { account, password } = draft
  const [roll, setRoll] = useState(0)
  const sample = examples[roll % examples.length]
  const [blocks, change] = useState(() => initial.map((type, id) => ({ type, id })))
  const [drag, setDrag] = useState<{ from: number; to: number }>()
  const nextId = useRef(blocks.length)
  const plan = generationPlan(
    people,
    draft,
    blocks.map((b) => b.type),
  )
  const resetting = !!(plan.resetAccounts || plan.resetPasswords)
  const combo = patternExample(drag ? moveBlock(blocks, drag.from, drag.to) : blocks, password.separator, roll)
  const validation = !plan.count
    ? '当前规则下没有需要生成的项目。'
    : plan.body.account?.mode === 'student' && plan.suffix && !validStudentId(plan.suffix)
      ? '统一后缀最多 64 个字符，不能包含空白或隐藏字符。'
      : plan.body.password?.mode === 'pattern'
        ? patternError(combo)
        : ''
  function submit() {
    if (resetting && !review) {
      setReview(true)
      return
    }
    void run(
      async () => {
        const result = await api<{ count: number }>('/events/' + contest.id + '/credentials/generate', plan.body)
        if (!Number.isInteger(result?.count) || result.count < 1 || result.count > people.length) throw new Error()
        complete('已为 ' + result.count + ' 位选手生成账号或密码。')
      },
      (e) => {
        if (e instanceof RequestError) return e.message
        setUncertain(true)
        return '无法确认生成结果，请关闭窗口并刷新名单核对。'
      },
    )
  }
  function remove(id: number) {
    change(blocks.filter((b) => b.id !== id))
  }
  const pattern = (
    <div className="stack gap-2">
      <small className="muted">拖动手柄调整方块顺序，也可用左右键移动，按 Delete 删除。</small>
      <div className="row">
        {blocks.map(({ type, id }, index) => (
          <div
            key={id}
            data-block={index}
            className={'row gap-0 rounded-lg border p-1 ' + (drag?.to === index ? 'bg-muted ring-2' : '')}
          >
            <Button
              className="touch-none cursor-grab"
              size="icon-sm"
              variant="ghost"
              aria-label={'移动第 ' + (index + 1) + ' 块'}
              onPointerDown={(e) => {
                if (e.isPrimary && e.button === 0) {
                  e.currentTarget.setPointerCapture(e.pointerId)
                  setDrag({ from: index, to: index })
                }
              }}
              onPointerMove={(e) => {
                if (!drag || !e.currentTarget.hasPointerCapture(e.pointerId)) return
                const target = document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>('[data-block]')
                if (target) setDrag({ ...drag, to: Number(target.dataset.block) })
              }}
              onPointerUp={() => {
                if (drag) change(moveBlock(blocks, drag.from, drag.to))
                setDrag(undefined)
              }}
              onLostPointerCapture={() => setDrag(undefined)}
              onKeyDown={(e) => {
                if (e.key === 'Delete') remove(id)
                if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
                  e.preventDefault()
                  const to = index + (e.key === 'ArrowLeft' ? -1 : 1)
                  if (blocks[to]) change(moveBlock(blocks, index, to))
                }
              }}
            >
              <GripVertical />
            </Button>
            <select
              aria-label={'第 ' + (index + 1) + ' 块'}
              className="border-0 shadow-none"
              value={type}
              onChange={(e) => change(blocks.map((b) => (b.id === id ? { id, type: e.target.value as BlockType } : b)))}
            >
              {keys(blockTypes).map((t) => (
                <option key={t} value={t}>
                  {blockTypes[t]} · {example(t, id + roll)}
                </option>
              ))}
            </select>
            <Button
              size="icon-sm"
              variant="ghost"
              aria-label={'删除第 ' + (index + 1) + ' 块'}
              onClick={() => remove(id)}
            >
              <X />
            </Button>
          </div>
        ))}
        {blocks.length < 20 && (
          <Button variant="outline" onClick={() => change([...blocks, { type: 'word', id: nextId.current++ }])}>
            <Plus />
            新建方块
          </Button>
        )}
      </div>
      <label className="row">
        分隔符
        <select
          value={password.separator}
          onChange={(e) => setDraft({ ...draft, password: { ...password, separator: e.target.value } })}
        >
          <option value="">无</option>
          <option value="random">随机</option>
          {separators.map((s) => (
            <option key={s}>{s}</option>
          ))}
        </select>
      </label>
    </div>
  )
  return (
    <Modal title={review ? '确认重设' : '生成账号密码'} busy={busy} close={close} className="sm:max-w-2xl">
      <p className="muted">
        {contest.name} ·{' '}
        {people.length === 1 ? people[0].name + ' ' + people[0].studentId : '已选 ' + people.length + ' 人'}
      </p>
      {!uncertain &&
        (review ? (
          <>
            <p>
              将为 {plan.count} 人生成凭据，其中会覆盖 {plan.resetAccounts} 个已有账号、{plan.resetPasswords}{' '}
              个已有密码。
            </p>
            <p className="error">此前导出的资料可能失效。比赛平台上的账号密码不会同步更新。</p>
          </>
        ) : (
          <>
            {keys(fields).map((key) => {
              const field = draft[key]
              const update = (patch: Partial<typeof field>) => setDraft({ ...draft, [key]: { ...field, ...patch } })
              return (
                <fieldset key={key} disabled={busy} className="stack min-w-0 gap-3 border-t pt-4">
                  <div className="row spread">
                    <label className="row">
                      <Checkbox
                        checked={field.enabled}
                        onCheckedChange={(v) => update({ enabled: v === true, overwrite: false })}
                      />
                      <b>生成{fields[key]}</b>
                    </label>
                    {field.enabled && (
                      <div className="row">
                        {[true, false].map((random) => (
                          <Button
                            key={String(random)}
                            size="sm"
                            variant={field.random === random ? 'default' : 'outline'}
                            aria-pressed={field.random === random}
                            onClick={() => update({ random })}
                          >
                            {key === 'account'
                              ? random
                                ? '全随机'
                                : '按学号生成'
                              : random
                                ? '随机强密码'
                                : '易记组合'}
                          </Button>
                        ))}
                      </div>
                    )}
                  </div>
                  {field.enabled && (
                    <>
                      {field.random ? (
                        <div className="row spread">
                          <label className="row">
                            {fields[key]}长度
                            <select value={field.length} onChange={(e) => update({ length: Number(e.target.value) })}>
                              {lengths.map((n) => (
                                <option key={n}>{n}</option>
                              ))}
                            </select>
                            位
                          </label>
                          <span className="muted">
                            {key === 'account' ? '小写字母和数字' : '大写、小写、数字和符号'}
                          </span>
                        </div>
                      ) : key === 'account' ? (
                        <label className="row">
                          统一后缀
                          <Input
                            className="max-w-52"
                            value={account.suffix}
                            onChange={(e) => setDraft({ ...draft, account: { ...account, suffix: e.target.value } })}
                            placeholder="例如 _acm"
                          />
                        </label>
                      ) : (
                        pattern
                      )}
                      {plan.existing[key] > 0 && (
                        <label className="row">
                          <Checkbox
                            checked={field.overwrite}
                            onCheckedChange={(v) => update({ overwrite: v === true })}
                          />
                          同时重设已有{fields[key]}（{plan.existing[key]} 人）
                        </label>
                      )}
                    </>
                  )}
                </fieldset>
              )
            })}
            {(account.enabled || password.enabled) && (
              <div className="note">
                <div className="row spread">
                  <b>格式示例</b>
                  <Button variant="ghost" disabled={busy} onClick={() => setRoll(roll + 1)}>
                    <RefreshCw />
                    换一组
                  </Button>
                </div>
                {account.enabled && (
                  <p>
                    账号　
                    <code>{account.random ? sample.account.slice(0, account.length) : '002710' + plan.suffix}</code>
                  </p>
                )}
                {password.enabled && (
                  <p>
                    密码　
                    <code>{password.random ? sample.password.slice(0, password.length) : combo || '未添加方块'}</code>
                  </p>
                )}
              </div>
            )}
            <p role="status">
              {validation ||
                (resetting ? '含重设项' : '只补空项') +
                  ' · 生成后 ' +
                  plan.ready +
                  '/' +
                  people.length +
                  ' 人账号密码齐全'}
            </p>
          </>
        ))}
      <Feedback error={error} />
      {!uncertain && (
        <Actions
          busy={busy}
          disabled={!!validation}
          cancel={review ? '返回修改' : '取消'}
          close={
            review
              ? () => {
                  setReview(false)
                  setError('')
                }
              : close
          }
          onConfirm={submit}
        >
          {review ? '确认重设' : resetting ? '核对变更' : '确认生成（' + plan.count + ' 人）'}
        </Actions>
      )}
    </Modal>
  )
}
