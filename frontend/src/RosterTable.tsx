import { useState, type ReactNode } from 'react'
import { ChevronLeft, ListFilter, Search, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Popover, PopoverTrigger, PopoverContent } from '@/components/ui/popover'
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from '@/components/ui/table'
import { keys, Status } from './shared'
import { mailFilters, mailStatuses } from './mail'
import {
  credentialState,
  credentialStates,
  dateText,
  detailLabel,
  emptyFilters,
  mailColumns,
  profileColumns,
  selectMatching,
  statuses,
  type Participant,
  type Profile,
  type Filters,
} from './roster'
import type { Roster } from './useRoster'

export function RosterFilters({ roster, busy }: { roster: Roster; busy: boolean }) {
  const { options, filters, filter, mail } = roster
  type Field = Exclude<keyof Filters, 'query'>
  const [open, setOpen] = useState(false)
  const [field, setField] = useState<Field>()
  const [search, setSearch] = useState('')
  const names: Partial<Record<Field, string>> = {}
  if (!mail) names.credentials = '账号密码'
  if (!detailLabel(mail)) names.status = '兑换码状态'
  if (mail?.showDelivery) names.mail = '投递状态'
  for (const item of options) names[item.key] = item.label
  const labels: Partial<Record<Field, Record<string, string>>> = {
    credentials: credentialStates,
    status: { unclaimed: '未领取', ...statuses },
    mail: mail?.kind === 'claim' ? mailFilters : mailStatuses,
  }
  const active = keys(names).filter((key) => filters[key] !== '')
  function label(key: Field, value: string | null) {
    return value === null ? '未填（空值）' : (labels[key]?.[value] ?? value)
  }
  function navigate(key?: Field) {
    setField(key)
    setSearch('')
  }
  const option = options.find((item) => item.key === field)
  const choices =
    field && labels[field]
      ? Object.keys(labels[field])
      : option
        ? [...(option.missing ? [null] : []), ...option.values]
        : []
  return (
    <div className="row w-full sm:min-w-64 sm:flex-1">
      <label className="relative min-w-0 flex-1 sm:max-w-72">
        <Search className="muted absolute top-2.5 left-3" />
        <Input
          type="search"
          aria-label="搜索选手"
          className="pl-9"
          disabled={busy}
          value={filters.query}
          placeholder="搜索选手"
          onChange={(e) => filter({ query: e.target.value })}
        />
      </label>
      <Popover
        open={open}
        onOpenChange={(v) => {
          setOpen(v)
          navigate()
        }}
      >
        <PopoverTrigger asChild>
          <Button variant="outline" disabled={busy}>
            <ListFilter />
            筛选{active.length || ''}
          </Button>
        </PopoverTrigger>
        <PopoverContent align="start" className="max-h-[min(25rem,60dvh)] overflow-auto p-1">
          {field ? (
            <>
              <div className="sticky top-0 z-10 bg-popover p-1">
                <Button variant="ghost" className="w-full justify-start" onClick={() => navigate()}>
                  <ChevronLeft />
                  {names[field]}
                </Button>
                {option && (
                  <Input
                    autoFocus
                    value={search}
                    placeholder="搜索选项"
                    aria-label="搜索选项"
                    onChange={(e) => setSearch(e.target.value)}
                  />
                )}
              </div>
              {choices
                .filter((v) => label(field, v).toLowerCase().includes(search.trim().toLowerCase()))
                .map((value) => (
                  <Button
                    key={value ?? ''}
                    variant={filters[field] === value ? 'secondary' : 'ghost'}
                    className="w-full justify-start"
                    onClick={() => {
                      filter({ [field]: value })
                      setOpen(false)
                    }}
                  >
                    <span className="truncate">{label(field, value)}</span>
                  </Button>
                ))}
            </>
          ) : (
            keys(names).map((key) => (
              <Button key={key} variant="ghost" className="w-full justify-start" onClick={() => navigate(key)}>
                {names[key]}
              </Button>
            ))
          )}
        </PopoverContent>
      </Popover>
      {active.length > 0 && (
        <div className="row basis-full">
          {active.map((key) => (
            <Button key={key} size="sm" variant="secondary" disabled={busy} onClick={() => filter({ [key]: '' })}>
              {names[key]} · <span className="max-w-32 truncate">{label(key, filters[key])}</span>
              <X />
            </Button>
          ))}
          <Button variant="ghost" size="sm" disabled={busy} onClick={() => filter(emptyFilters())}>
            清除筛选
          </Button>
        </div>
      )}
    </div>
  )
}

type TableProps = { roster: Roster; busy: boolean; actions?: (row: Participant) => ReactNode }
export function RosterTable(props: TableProps) {
  const { visible, members, page, setPage } = props.roster
  const size = 80
  const last = Math.max(0, Math.ceil(visible.length / size) - 1)
  const current = Math.min(page, last)
  if (!visible.length) return <p className="empty">{members.length ? '没有符合筛选条件的选手' : '暂无选手'}</p>
  return (
    <>
      {last > 0 && (
        <p className="muted">
          当前显示第 {current * size + 1} 至 {Math.min((current + 1) * size, visible.length)} 人，表头全选将跨页选中全部{' '}
          {visible.length} 人。
        </p>
      )}
      <ProfileTable rows={visible.slice(current * size, (current + 1) * size)} {...props} />
      {last > 0 && (
        <div className="row end">
          <Button variant="outline" size="sm" disabled={!current} onClick={() => setPage(current - 1)}>
            上一页
          </Button>
          {current + 1} / {last + 1}
          <Button variant="outline" size="sm" disabled={current === last} onClick={() => setPage(current + 1)}>
            下一页
          </Button>
        </div>
      )}
    </>
  )
}

export function ProfileTable({
  rows,
  roster: r,
  busy,
  actions,
}: Partial<TableProps> & { rows: (Profile | Participant)[] }) {
  const mail = r?.mail
  const columns = mail ? mailColumns : profileColumns
  const detail = detailLabel(mail)
  const state = detail || '兑换码状态'
  return (
    <Table className="roster" aria-label={mail ? '邮件投递记录' : r ? '选手名单' : '选手导入预览'}>
      <TableHeader>
        <TableRow>
          {r && (
            <TableHead>
              <label className="row">
                <Checkbox
                  aria-label={
                    r.visible.length > rows.length ? '跨页全选全部 ' + r.visible.length + ' 人' : '全选当前筛选结果'
                  }
                  disabled={busy}
                  checked={r.chosen.length === r.visible.length || (r.chosen.length ? 'indeterminate' : false)}
                  onCheckedChange={(v) => r.setSelected(selectMatching(r.visible, v === true))}
                />
                <span className="min-[761px]:sr-only">全选当前结果</span>
              </label>
            </TableHead>
          )}
          {Object.values(columns).map((name) => (
            <TableHead key={name}>{name}</TableHead>
          ))}
          {r && (
            <>
              {!mail && <TableHead>账号密码</TableHead>}
              <TableHead>{state}</TableHead>
              {!mail ? (
                <TableHead>领取时间</TableHead>
              ) : (
                mail.showDelivery && (
                  <>
                    <TableHead>投递状态</TableHead>
                    <TableHead>更新时间</TableHead>
                  </>
                )
              )}
              {actions && <TableHead className="text-right">操作</TableHead>}
            </>
          )}
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((row, index) => {
          const person = 'id' in row ? row : undefined
          const delivery = person && mail?.rows.get(person.id)
          const selected = person && r?.selected.has(person.id)
          return (
            <TableRow key={person?.id ?? index} data-state={selected ? 'selected' : undefined}>
              {person && r && (
                <TableCell>
                  <Checkbox
                    checked={selected}
                    disabled={busy}
                    aria-label={'选择 ' + (row.studentId || row.email)}
                    onCheckedChange={(v) => {
                      const ids = new Set(r.selected)
                      if (v) ids.add(person.id)
                      else ids.delete(person.id)
                      r.setSelected(ids)
                    }}
                  />
                </TableCell>
              )}
              {keys(columns).map((key) => (
                <TableCell key={key} data-label={columns[key]}>
                  {row[key] || '—'}
                </TableCell>
              ))}
              {person && r && (
                <>
                  {!mail && (
                    <TableCell data-label="账号密码">
                      <Status good={credentialState(person) === 'complete'}>
                        {credentialStates[credentialState(person)]}
                      </Status>
                    </TableCell>
                  )}
                  <TableCell data-label={state}>
                    {detail ? (
                      <div>
                        {delivery?.detail}
                        {delivery?.sentDetail && (
                          <small className="muted block">上次发送 · {delivery.sentDetail}</small>
                        )}
                      </div>
                    ) : (
                      <Status good={person.status === 'claimed'}>{statuses[person.status]}</Status>
                    )}
                  </TableCell>
                  {!mail ? (
                    <TableCell data-label="领取时间">{person.claimedAt ? dateText(person.claimedAt) : '—'}</TableCell>
                  ) : (
                    mail.showDelivery && (
                      <>
                        <TableCell data-label="投递状态">
                          <Status good={delivery?.status === 'delivered'} bad={delivery?.status === 'failed'}>
                            {mailFilters[delivery?.status ?? 'none']}
                          </Status>
                        </TableCell>
                        <TableCell data-label="更新时间">
                          {delivery?.updatedAt ? dateText(delivery.updatedAt) : '—'}
                        </TableCell>
                      </>
                    )
                  )}
                  {actions && <TableCell className="actions">{actions(person)}</TableCell>}
                </>
              )}
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}
