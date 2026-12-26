import { useEffect, useState } from 'react'
import { RefreshCw, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Checkbox } from '@/components/ui/checkbox'
import { Table, TableHeader, TableHead, TableBody, TableRow, TableCell } from '@/components/ui/table'
import { type AdminApi, auditPath, deleteAudit, explain } from './api'
import { dateText } from './roster'
import { Actions, Feedback, Modal, useTask } from './shared'

interface Entry {
  id: number
  action: string
  target: string
  result: string
  createdAt: string
}

export default function Audit({ api }: { api: AdminApi }) {
  const [entries, setEntries] = useState<Entry[]>([])
  const [selected, select] = useState(new Set<number>())
  const [pending, confirm] = useState<Entry[]>([])
  const [start, setStart] = useState('')
  const [end, setEnd] = useState('')
  const [version, reload] = useState(0)
  const [notice, setNotice] = useState('')
  const [loading, setLoading] = useState(true)
  const { busy, error, setError, run } = useTask()
  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    select(new Set())
    setEntries([])
    setError('')
    setLoading(true)
    async function load() {
      try {
        const rows = await api<Entry[]>(auditPath(start, end), undefined, undefined, signal)
        if (!signal.aborted) setEntries(rows)
      } catch (e) {
        if (!signal.aborted) setError(explain(e))
      } finally {
        if (!signal.aborted) setLoading(false)
      }
    }
    void load()
    return () => controller.abort()
  }, [start, end, version, api, setError])
  function remove() {
    void run(async () => {
      await deleteAudit(
        api,
        pending.map((r) => r.id),
      )
      setNotice('已删除 ' + pending.length + ' 条日志。')
      confirm([])
      reload((v) => v + 1)
    })
  }
  return (
    <>
      <div className="row spread">
        <h1>审计日志</h1>
        <div className="row">
          <Button
            variant="outline"
            disabled={busy || loading}
            onClick={() => {
              setNotice('')
              reload((v) => v + 1)
            }}
          >
            <RefreshCw />
            刷新
          </Button>
          <Button
            variant="outline"
            className="error"
            disabled={busy || !selected.size}
            onClick={() => confirm(entries.filter((r) => selected.has(r.id)))}
          >
            <Trash2 />
            删除所选{selected.size ? '（' + selected.size + '）' : ''}
          </Button>
        </div>
      </div>
      <Feedback error={!pending.length ? error : ''} notice={notice} />
      <Card className="gap-0 py-0 overflow-hidden">
        <div className="row p-4" onChange={() => setNotice('')}>
          <label className="row">
            开始日期
            <Input className="w-auto" type="date" value={start} onChange={(e) => setStart(e.target.value)} />
          </label>
          <label className="row">
            结束日期
            <Input className="w-auto" type="date" value={end} onChange={(e) => setEnd(e.target.value)} />
          </label>
          <Button
            variant="ghost"
            disabled={!start && !end}
            onClick={() => {
              setStart('')
              setEnd('')
              setNotice('')
            }}
          >
            清空日期
          </Button>
          {entries.length === 200 && <small className="muted">仅显示最近 200 条</small>}
        </div>
        {!entries.length ? (
          <p className="empty">{loading ? '正在加载…' : '暂无操作记录'}</p>
        ) : (
          <Table className="roster" aria-label="审计日志">
            <TableHeader>
              <TableRow>
                <TableHead>
                  <Checkbox
                    aria-label="全选当前日志"
                    checked={selected.size === entries.length || (selected.size ? 'indeterminate' : false)}
                    onCheckedChange={(v) => select(new Set(v ? entries.map((r) => r.id) : []))}
                  />
                </TableHead>
                {['时间', '操作', '对象', '结果', '管理'].map((k) => (
                  <TableHead key={k}>{k}</TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {entries.map((r) => (
                <TableRow key={r.id}>
                  <TableCell>
                    <Checkbox
                      aria-label={'选择日志 #' + r.id}
                      checked={selected.has(r.id)}
                      onCheckedChange={(v) => {
                        const next = new Set(selected)
                        if (v) next.add(r.id)
                        else next.delete(r.id)
                        select(next)
                      }}
                    />
                  </TableCell>
                  <TableCell data-label="时间">{dateText(r.createdAt)}</TableCell>
                  <TableCell data-label="操作">{r.action}</TableCell>
                  <TableCell data-label="对象">{r.target}</TableCell>
                  <TableCell data-label="结果" className={r.result === '失败' ? 'error' : ''}>
                    {r.result}
                  </TableCell>
                  <TableCell className="actions">
                    <Button
                      size="sm"
                      variant="ghost"
                      className="error"
                      aria-label={'删除日志 #' + r.id}
                      onClick={() => confirm([r])}
                    >
                      删除
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Card>
      {pending.length > 0 && (
        <Modal title="删除审计日志" busy={busy} close={() => confirm([])}>
          {pending.length === 1 && (
            <p>
              {dateText(pending[0].createdAt)}　{pending[0].action}　{pending[0].target}
            </p>
          )}
          <p>将永久删除 {pending.length} 条日志，无法恢复。</p>
          <Feedback error={error} />
          <Actions close={() => confirm([])} busy={busy} danger onConfirm={remove}>
            确认删除
          </Actions>
        </Modal>
      )}
    </>
  )
}
