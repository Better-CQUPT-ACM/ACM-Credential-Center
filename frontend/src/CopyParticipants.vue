<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { Info } from '@lucide/vue'
import { explain, RequestError, type AdminApi } from './api'
import type { ListKind, MailState } from './mail'
import { contestDraft, contestPayload, copySelection, emptyFilters, listNames, rosterBatchLimit,
  windowStatus, type Contest, type Participant } from './roster'
import { rosterRequests, useRoster } from './useRoster'
import EventFields from './EventFields.vue'
import Modal from './Modal.vue'
import RosterTable from './RosterTable.vue'
import RosterToolbar from './RosterToolbar.vue'

const props = defineProps<{ api: AdminApi; contest: Contest; people?: Participant[]; mail?: MailState }>()
const emit = defineEmits<{ close: []; complete: [message: string] }>()
// 从名单发起时固定勾选和名单版本，避免投递轮询改变确认范围。
const outgoing = props.people && copySelection(props.people, props.mail)
const others = ref<(Contest & { closed: boolean })[]>([])
const otherID = ref<number>()
const creating = computed(() => !!outgoing && otherID.value === 0)
const draft = ref(contestDraft())
if (props.mail?.kind === 'promotion' && outgoing) {
  const names = new Set(outgoing.ids.map(id => props.mail!.rows.get(id)?.detail))
  if (names.size === 1) draft.value.name = [...names][0] ?? ''
}
const sources = { roster: '选手名单', ...listNames }
const kind = ref<'roster' | ListKind>('roster')
const { rows, mail, members, filters, options, visible, selected, chosen, selectAll } = useRoster()
const count = computed(() => outgoing?.ids.length ?? chosen.value.length)
const loading = ref(true)
const busy = ref(false)
const error = ref('')

onMounted(async () => {
  try {
    const events = await props.api<Contest[]>('/events')
    const now = Date.now()
    others.value = events.filter(e => e.id !== props.contest.id)
      .map(e => ({ ...e, closed: windowStatus(e, now) === '已截止' }))
    if (outgoing && others.value.every(e => e.closed)) otherID.value = 0
  } catch (e) {
    error.value = explain(e)
  } finally {
    loading.value = false
  }
})

watch([otherID, kind], async ([id, source], _, cleanup) => {
  error.value = ''
  if (outgoing || !id) return
  const controller = new AbortController()
  const { signal } = controller
  cleanup(() => controller.abort())
  loading.value = true
  filters.value = emptyFilters()
  rows.value = []
  mail.value = undefined
  try {
    const [people, state] = await Promise.all(rosterRequests(props.api, id, source, signal))
    if (signal.aborted) return
    mail.value = state
    rows.value = people
  } catch (e) {
    if (!signal.aborted) error.value = explain(e)
  } finally {
    if (!signal.aborted) loading.value = false
  }
})

const ready = computed(() => !busy.value && !loading.value && otherID.value !== undefined &&
  count.value > 0 && count.value <= rosterBatchLimit)

async function submit() {
  if (!ready.value) return
  const source = outgoing ? props.contest.id : otherID.value
  const dest = outgoing ? others.value.find(e => e.id === otherID.value) : props.contest
  const newEvent = creating.value ? contestPayload(draft.value) : undefined
  if (!dest && !newEvent) {
    error.value = '请填写赛事名称，并确保截止时间晚于开始时间。'
    return
  }
  const selection = outgoing ?? copySelection(chosen.value, mail.value)
  busy.value = true
  error.value = ''
  try {
    const result = await props.api<{ targetEventId: number; copied: number; skipped: number }>(
      '/events/' + source + '/participants/copy', { ...selection, targetEventId: dest?.id, newEvent })
    if (result.copied + result.skipped !== selection.ids.length || (dest && result.targetEventId !== dest.id)) throw new Error()
    const skipped = result.skipped ? '已跳过 ' + result.skipped + ' 名学号重复的选手。' : ''
    emit('complete', '已向「' + (dest?.name ?? draft.value.name) + '」导入 ' + result.copied + ' 人。' + skipped)
  } catch (e) {
    error.value = e instanceof RequestError ? e.message : '提交结果未知，请先刷新赛事并核对目标名单。'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal :title="outgoing ? '复制到其他比赛' : '从其他比赛导入'" :busy="busy"
    :class="outgoing ? 'enroll-dialog' : 'import-dialog'" @close="emit('close')">
    <div class="row spread">
      <b>{{ outgoing ? '来源' : '导入到' }}「{{ contest.name }}」</b>
      <span v-if="outgoing" class="badge">已选 {{ count }} 人</span>
    </div>
    <label class="field">{{ outgoing ? '目标比赛' : '来源比赛' }}
      <select v-model="otherID" :disabled="busy || (!others.length && !outgoing)">
        <option :value="undefined" disabled>{{ !outgoing && !loading && !others.length ? '暂无其他比赛' : '请选择比赛' }}</option>
        <option v-if="outgoing" :value="0">新建赛事并复制</option>
        <option v-for="event in others" :key="event.id" :value="event.id" :disabled="!!outgoing && event.closed">
          {{ event.name }}（#{{ event.id }}，{{ outgoing && event.closed ? '领取已截止' : event.total + ' 人' }}）
        </option>
      </select>
    </label>
    <form v-if="creating" id="new-copy-event" class="stack" @submit.prevent="submit">
      <EventFields v-model="draft" :busy="busy" />
    </form>
    <template v-if="!outgoing && otherID">
      <nav class="event-tabs" aria-label="来源名单">
        <button v-for="(label, key) in sources" :key="key" :aria-pressed="kind === key"
          :disabled="busy" @click="kind = key">{{ label }}</button>
      </nav>
      <div v-if="members.length" class="card roster-card">
        <RosterToolbar v-model="filters" picker :options="options" :chosen="chosen" :matched="visible.length"
          :total="members.length" :busy="busy" :mail="mail" />
        <div v-if="visible.length" class="table-card">
          <RosterTable v-model="selected" v-model:all="selectAll" picker :rows="visible" :mail="mail" :busy="busy" />
        </div>
        <p v-else class="empty">没有符合条件的选手</p>
      </div>
      <p v-else-if="!loading && !error" class="muted">该比赛的{{ sources[kind] }}为空。</p>
    </template>
    <p v-if="loading" class="muted" role="status">正在加载…</p>
    <div class="list-note">
      <Info />
      <p>只复制姓名、学号、邮箱、类别、学院和考场号。<template v-if="!creating">已有学号会跳过。</template>账号密码需重新生成，领取和通知记录留在原比赛。</p>
    </div>
    <p v-if="count > rosterBatchLimit" class="error">每次最多选择 {{ rosterBatchLimit }} 人。</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <div class="row end dialog-actions">
      <span v-if="!outgoing && count" class="badge">已选 {{ count }} 人</span>
      <button :disabled="busy" @click="emit('close')">取消</button>
      <button class="primary" :disabled="!ready" :form="creating ? 'new-copy-event' : undefined"
        @click="!creating && submit()">{{ busy ? '处理中…' : creating ? '创建并复制' : outgoing ? '确认复制' : '确认导入' }}</button>
    </div>
  </Modal>
</template>

<style scoped>
.table-card { max-height: 37dvh }
@media (width > 900px) {
  .table-card :deep(th) { position: sticky; top: 0; z-index: 1 }
}
</style>
