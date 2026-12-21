import { computed, ref, shallowRef, watch } from 'vue'
import type { AdminApi } from './api'
import { mailPath, mailState, type MailKind, type MailReport, type MailState } from './mail'
import { emptyFilters, filterOptions, filterRoster, participant, selectMatching, type Participant } from './roster'

export function rosterRequests(api: AdminApi, eventID: number, kind: 'roster' | MailKind, signal?: AbortSignal) {
  return [
    api<Participant[]>('/events/' + eventID + '/participants', undefined, undefined, signal).then(rows => rows.map(participant)),
    kind === 'roster' ? undefined : api<MailReport>(mailPath(eventID, kind), undefined, undefined, signal)
      .then(report => mailState(report, kind)),
  ] as const
}

export function useRoster() {
  const rows = shallowRef<Participant[]>([])
  const mail = shallowRef<MailState>()
  const filters = ref(emptyFilters())
  const selected = ref(new Set<number>())
  const members = computed(() => {
    const state = mail.value
    return state && state.kind !== 'claim' ? rows.value.filter(row => state.rows.has(row.id)) : rows.value
  })
  const options = computed(() => filterOptions(members.value, mail.value))
  const visible = computed(() => filterRoster(members.value, filters.value, mail.value))
  const chosen = computed(() => visible.value.filter(row => selected.value.has(row.id)))
  const selectAll = computed({
    get: () => !!visible.value.length && chosen.value.length === visible.value.length,
    set: checked => { selected.value = selectMatching(visible.value, checked) },
  })
  watch(filters, () => selected.value.clear(), { deep: true })
  return { rows, mail, filters, members, options, visible, chosen, selected, selectAll }
}
