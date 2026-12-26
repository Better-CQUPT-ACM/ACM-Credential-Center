import { useMemo, useState } from 'react'
import type { AdminApi } from './api'
import { mailPath, mailState, type MailKind, type MailReport, type MailState } from './mail'
import { emptyFilters, filterOptions, filterRoster, participant, type Filters, type Participant } from './roster'

export function rosterRequests(api: AdminApi, eventID: number, kind: 'roster' | MailKind, signal?: AbortSignal) {
  return [
    api<Participant[]>('/events/' + eventID + '/participants', undefined, undefined, signal).then((rows) =>
      rows.map(participant),
    ),
    kind === 'roster'
      ? undefined
      : api<MailReport>(mailPath(eventID, kind), undefined, undefined, signal).then((report) =>
          mailState(report, kind),
        ),
  ] as const
}

export function useRoster() {
  const [rows, setRows] = useState<Participant[]>([])
  const [mail, setMail] = useState<MailState>()
  const [filters, setFilters] = useState(emptyFilters)
  const [page, setPage] = useState(0)
  const [selected, setSelected] = useState(new Set<number>())
  const members = useMemo(
    () => (mail && mail.kind !== 'claim' ? rows.filter((row) => mail.rows.has(row.id)) : rows),
    [rows, mail],
  )
  const options = useMemo(() => filterOptions(members, mail), [members, mail])
  const visible = useMemo(() => filterRoster(members, filters, mail), [members, filters, mail])
  const chosen = visible.filter((row) => selected.has(row.id))
  function filter(patch: Partial<Filters>) {
    setPage(0)
    setFilters({ ...filters, ...patch })
    setSelected(new Set())
  }
  return {
    rows,
    setRows,
    mail,
    setMail,
    filters,
    setFilters,
    filter,
    page,
    setPage,
    selected,
    setSelected,
    members,
    options,
    visible,
    chosen,
  }
}

export type Roster = ReturnType<typeof useRoster>
