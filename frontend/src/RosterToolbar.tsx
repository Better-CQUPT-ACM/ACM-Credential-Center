import type { ReactNode } from 'react'
import { ChevronDown, Copy, Download, Ellipsis, FileUp, UserPlus, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem as Item,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  canMail,
  canManageEntry,
  listRequest,
  mailActions,
  mailBatchLimit,
  mailRequest,
  type ListKind,
  type MailPlan,
} from './mail'
import {
  batchOperations,
  credentialState,
  eligible,
  listNames,
  operations,
  rosterBatchLimit,
  type Operation,
  type Participant,
} from './roster'
import { keys } from './shared'
import { RosterFilters, RosterTable } from './RosterTable'
import type { Roster } from './useRoster'

export type Panel =
  | { type: 'file' | 'single'; person?: Participant }
  | { type: 'copy' | 'import' | 'export' | 'edit' | 'delete' }
  | { type: 'operation'; mode: Operation; people: Participant[] }
  | { type: 'mail'; plan: MailPlan }
type Props = {
  roster: Roster
  busy: boolean
  open: (panel: Panel) => void
  add: (kind: ListKind) => void
  prepare: (plan?: MailPlan) => void
  unclaimed: () => void
  back: () => void
}

function Menu({ button, children }: { button: ReactNode; children: ReactNode }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>{button}</DropdownMenuTrigger>
      <DropdownMenuContent align="end">{children}</DropdownMenuContent>
    </DropdownMenu>
  )
}

export default function RosterToolbar({ roster: r, busy, open, add, prepare, unclaimed, back }: Props) {
  const { chosen, mail, members, visible } = r
  const allowed = mail ? [] : batchOperations(chosen)
  const remaining = visible.filter((row) => row.status !== 'claimed').length
  const list = mail && mail.kind !== 'claim' ? mail.kind : undefined
  const tooMany = chosen.length > rosterBatchLimit
  const blocked = mail && list && chosen.some((p) => !canManageEntry(mail, p))
  function operate(mode: Operation, people = chosen) {
    open({ type: 'operation', mode, people })
  }
  function actions(person: Participant) {
    const identity = person.studentId || person.email
    const editable = mail && canManageEntry(mail, person)
    const available = mail ? keys(mailActions).filter((a) => canMail(mail, person, a)) : []
    if (mail && !editable && !available.length) return <span className="muted">—</span>
    return (
      <Menu
        button={
          <Button size="icon-sm" variant="ghost" disabled={busy} aria-label={'操作 ' + identity}>
            <Ellipsis />
          </Button>
        }
      >
        {mail ? (
          <>
            {editable && list && (
              <Item onSelect={() => prepare(listRequest(list, [person], 'edit', mail))}>
                {list === 'award' ? '编辑奖项' : '编辑赛事名'}
              </Item>
            )}
            {available.map((mode) => (
              <Item key={mode} onSelect={() => prepare(mailRequest(mail, [person], mode))}>
                {mailActions[mode]}
              </Item>
            ))}
            {editable && list && (
              <Item variant="destructive" onSelect={() => prepare(listRequest(list, [person], 'remove', mail))}>
                移出名单
              </Item>
            )}
          </>
        ) : (
          <>
            <Item onSelect={() => open({ type: 'single', person })}>编辑选手</Item>
            {eligible(person, 'student-id') && <Item onSelect={() => operate('student-id', [person])}>补录学号</Item>}
            {keys(operations)
              .filter((mode) => eligible(person, mode))
              .map((mode) => (
                <Item
                  key={mode}
                  variant={mode === 'delete' ? 'destructive' : 'default'}
                  onSelect={() => operate(mode, [person])}
                >
                  {operations[mode]}
                </Item>
              ))}
          </>
        )}
      </Menu>
    )
  }
  return (
    <>
      <div className="row spread sm:gap-3 max-sm:[&>button]:px-2 max-sm:[&>button>svg:first-child]:hidden">
        <RosterFilters roster={r} busy={busy} />
        <span className="muted text-xs" role="status">
          {visible.length === members.length
            ? '共 ' + members.length
            : '匹配 ' + visible.length + ' / ' + members.length}{' '}
          人
        </span>
        {!mail && (
          <>
            <Menu
              button={
                <Button variant="outline" disabled={busy || !members.length}>
                  <Download />
                  导出
                  <ChevronDown />
                </Button>
              }
            >
              <Item onSelect={() => open({ type: 'export' })}>导出账号密码</Item>
              <Item disabled={!remaining} onSelect={unclaimed}>
                导出未领取邮箱（当前结果 {remaining} 人）
              </Item>
            </Menu>
            <Button variant="outline" disabled={busy} onClick={() => open({ type: 'single' })}>
              <UserPlus />
              添加选手
            </Button>
            <Menu
              button={
                <Button disabled={busy}>
                  <FileUp />
                  批量导入
                  <ChevronDown />
                </Button>
              }
            >
              <Item onSelect={() => open({ type: 'file' })}>从文件导入</Item>
              <Item onSelect={() => open({ type: 'import' })}>从其他比赛导入</Item>
            </Menu>
          </>
        )}
        {list && (
          <Button variant="outline" disabled={busy} onClick={back}>
            从选手名单添加
          </Button>
        )}
      </div>
      {chosen.length > 0 && (
        <div className="row rounded-lg bg-muted p-2">
          <Button variant="ghost" aria-label="清空选择" disabled={busy} onClick={() => r.setSelected(new Set())}>
            <X />
            已选 {chosen.length} 人
          </Button>
          {tooMany && <span>批量操作每次最多 {rosterBatchLimit} 人</span>}
          {allowed
            .filter((m) => m !== 'delete')
            .map((mode) => (
              <Button
                key={mode}
                variant={mode === 'issue' ? 'default' : 'outline'}
                disabled={busy}
                onClick={() => operate(mode)}
              >
                {operations[mode]}
              </Button>
            ))}
          {mail?.kind !== 'claim' && (
            <Button variant="outline" disabled={busy || tooMany} onClick={() => open({ type: 'copy' })}>
              <Copy />
              复制到其他比赛
            </Button>
          )}
          {!mail && (
            <Menu
              button={
                <Button variant="outline" disabled={busy || tooMany}>
                  加入名单
                  <ChevronDown />
                </Button>
              }
            >
              {keys(listNames).map((kind) => (
                <Item key={kind} onSelect={() => add(kind)}>
                  {listNames[kind]}
                </Item>
              ))}
            </Menu>
          )}
          {allowed.includes('delete') && (
            <Button className="error" variant="ghost" disabled={busy} onClick={() => operate('delete')}>
              删除选手
            </Button>
          )}
          {allowed.includes('generate') && !allowed.includes('issue') && (
            <small className="muted">
              {chosen.filter((p) => !p.studentId).length} 人待补学号 ·{' '}
              {chosen.filter((p) => credentialState(p) !== 'complete').length} 人待补齐账号密码
            </small>
          )}
          {list && (
            <Button
              variant="outline"
              className="error"
              disabled={busy || !!blocked || chosen.length > mailBatchLimit}
              onClick={() => prepare(listRequest(list, chosen, 'remove', mail))}
            >
              移出名单
            </Button>
          )}
          {blocked && <small>请先取消勾选排队中或发送中的选手。</small>}
          {mail?.enabled &&
            keys(mailActions).map((mode) => (
              <Button
                key={mode}
                variant={mode === 'send' ? 'default' : 'outline'}
                disabled={busy || chosen.length > mailBatchLimit || !chosen.every((p) => canMail(mail, p, mode))}
                onClick={() => prepare(mailRequest(mail, chosen, mode))}
              >
                批量{mailActions[mode]}
              </Button>
            ))}
        </div>
      )}
      <RosterTable roster={r} busy={busy} actions={actions} />
    </>
  )
}
