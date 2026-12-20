<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { ArrowLeft, ListPlus, Pencil, RefreshCw, Search } from '@lucide/vue'
import { type AdminApi, explain, RequestError } from './api'
import { canMail, mailActions, mailBatchLimit, mailCounts, mailFilters, mailKinds, mailPath, mailRequest, mailState, mailSubmission, retainMailSelection,
  canManageEntry, listRequest, saveInterval, validInterval,
  type ListKind, type MailAction, type MailPlan, type MailReport, type MailState, type QueueAction } from './mail'
import Enrollment from './Enrollment.vue'
import CredentialGenerator from './CredentialGenerator.vue'
import CredentialExport from './CredentialExport.vue'
import EventForm from './EventForm.vue'
import MailComposer from './MailComposer.vue'
import MailQueue from './MailQueue.vue'
import Modal from './Modal.vue'
import RosterAction from './RosterAction.vue'
import RosterTable from './RosterTable.vue'
import RosterToolbar from './RosterToolbar.vue'
import { dateText, download, emptyFilters, filterOptions, filterRoster, participant, selectMatching,
  statuses, summary, unclaimedCsv, type Contest, type ContestDetails, type Operation, type Participant } from './roster'

const props = defineProps<{ api: AdminApi; contest: Contest }>()
const emit = defineEmits<{ back: []; templates: []; updated: [details: ContestDetails] }>()
const endpoint = '/events/' + props.contest.id
const editing = ref(false)
const tabs = { roster: '选手名单', ...mailKinds }
const tab = ref<keyof typeof tabs>('roster')
const rows = shallowRef<Participant[]>([])
const mail = shallowRef<MailState>()
const listNames = { promotion: '晋级名单', award: '获奖名单' }
const list = computed(() => tab.value === 'promotion' || tab.value === 'award' ? tab.value : undefined)
const members = computed(() => list.value ? rows.value.filter(row => mail.value?.rows.has(row.id)) : rows.value)
const showSending = computed(() => mail.value?.enabled && (!list.value || members.value.length > 0))
const counts = computed(() => mail.value ? mailCounts(mail.value, members.value) : {})
const pendingMail = ref<MailPlan>()
const listError = ref('')
watch(pendingMail, () => { listError.value = '' })
const interval = ref(props.contest.mailIntervalSeconds ?? 3)
const seconds = ref<number | ''>(interval.value)
const stats = computed(() => summary(rows.value))
const filters = ref(emptyFilters())
const more = ref(false)
const options = computed(() => filterOptions(members.value))
const controls = computed(() => options.value.filter(item => !item.more || more.value || filters.value[item.key] !== ''))
const visible = computed(() => filterRoster(members.value, filters.value, mail.value))
const remaining = computed(() => visible.value.filter(row => row.status !== 'claimed').length)
const selected = ref(new Set<number>())
const chosen = computed(() => visible.value.filter(row => selected.value.has(row.id)))
const canRemove = computed(() => !!list.value && chosen.value.length > 0 && chosen.value.length <= mailBatchLimit &&
  chosen.value.every(row => canManageEntry(mail.value!, row, 'remove')))
const selectAll = computed({
  get: () => !!visible.value.length && chosen.value.length === visible.value.length,
  set: checked => { selected.value = selectMatching(visible.value, checked) },
})
const enrollment = shallowRef<{ mode: 'file' | 'single'; person?: Participant }>()
const action = shallowRef<{ mode: Operation; people: Participant[] }>()
const exporting = ref(false)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const deleting = ref(false)
const confirmation = ref('')
const deleteError = ref('')

watch(filters, () => {
  selected.value.clear()
  action.value = pendingMail.value = undefined
}, { deep: true })

function syncMail(previous: MailState, next: MailState) {
  if (mail.value !== previous || busy.value || tab.value !== next.kind) return
  mail.value = next
  if (selected.value.size) selected.value = retainMailSelection(previous, next, visible.value, selected.value)
  if (validInterval(next.mailIntervalSeconds)) {
    if (seconds.value === interval.value) seconds.value = next.mailIntervalSeconds
    interval.value = next.mailIntervalSeconds
  }
}

async function load(message = '', failure = '') {
  enrollment.value = action.value = pendingMail.value = undefined
  busy.value = true
  selected.value.clear()
  error.value = failure
  notice.value = message
  const kind = tab.value
  const [roster, report] = await Promise.allSettled([
    props.api<Participant[]>(endpoint + '/participants').then(rows => rows.map(participant)),
    kind === 'roster' ? undefined : props.api<MailReport>(mailPath(props.contest.id, kind)).then(data => mailState(data, kind)),
  ])
  rows.value = roster.status === 'fulfilled' ? roster.value : []
  mail.value = report.status === 'fulfilled' ? report.value : undefined
  const current = mail.value?.mailIntervalSeconds
  if (validInterval(current)) seconds.value = interval.value = current
  if (!mail.value) filters.value.mail = ''
  if (roster.status === 'rejected') error.value = explain(roster.reason)
  busy.value = false
}
onMounted(() => load())

function changeTab(next: keyof typeof tabs, message = '') {
  if (tab.value === next) return
  tab.value = next
  filters.value = emptyFilters()
  more.value = false
  seconds.value = interval.value
  mail.value = undefined
  load(message)
}

function eventSaved(details: ContestDetails) {
  const windowChanged = details.startsAt !== props.contest.startsAt || details.endsAt !== props.contest.endsAt
  editing.value = false
  emit('updated', details)
  notice.value = '赛事信息已保存。'
  if (windowChanged) load(notice.value)
}

async function updateInterval() {
  if (busy.value || !validInterval(seconds.value) || seconds.value === interval.value) return
  busy.value = true
  error.value = notice.value = ''
  try {
    interval.value = await saveInterval(props.api, props.contest.id, seconds.value)
    notice.value = '发送间隔已保存。'
  } catch (e) {
    error.value = e instanceof RequestError ? e.message : '无法确认保存结果，请重新进入赛事核对。'
  } finally {
    busy.value = false
  }
}

function operate(mode: Operation, person?: Participant) {
  action.value = { mode, people: person ? [person] : chosen.value }
}

async function addToList(kind: ListKind) {
  if (busy.value) return
  busy.value = true
  error.value = notice.value = ''
  try {
    const report = await props.api<MailReport>(mailPath(props.contest.id, kind))
    const existing = new Set(report.rows.map(row => row.id))
    const people = chosen.value.filter(row => !existing.has(row.id))
    if (!people.length) {
      notice.value = '所选选手均已在' + listNames[kind] + '中。'
      return
    }
    pendingMail.value = listRequest(kind, people, 'add')
  } catch (e) {
    error.value = explain(e)
  } finally {
    busy.value = false
  }
}

function manageEntry(mode: 'edit' | 'remove', person?: Participant) {
  if (busy.value || !list.value) return
  pendingMail.value = listRequest(list.value, person ? [person] : chosen.value, mode, mail.value)
}

function prepareMail(mode: MailAction, person?: Participant) {
  if (busy.value || !mail.value) return
  const plan = mailRequest(mail.value, person ? [person] : chosen.value, mode)
  if (!plan) return
  if (mode === 'refresh') submitMail(plan)
  else pendingMail.value = plan
}

async function submitMail(plan: MailPlan) {
  if (busy.value || (plan.action !== 'refresh' && pendingMail.value !== plan)) return
  const body = mailSubmission(plan)
  if (!body) return
  listError.value = ''
  busy.value = true
  let message = ''
  let failure = ''
  try {
    const { count } = await props.api<{ count: number }>(mailPath(props.contest.id, plan.kind, plan.action), body)
    if (count !== plan.body.ids.length) throw new Error()
    if (plan.action === 'add' && plan.kind !== 'claim') {
      changeTab(plan.kind, count + ' 人已加入' + listNames[plan.kind] + '，尚未发送邮件。')
      return
    }
    if (plan.action === 'edit') message = '名单已更新，未发送邮件。'
    else if (plan.action === 'remove') message = count + ' 人已移出名单。'
    else message = plan.action === 'refresh' ? '已提交投递查询。' : count + ' 封邮件已加入发送队列。'
  } catch (e) {
    if (e instanceof RequestError && e.status === 401) return
    failure = e instanceof RequestError && e.status < 500 ? e.message : '提交结果未知，请刷新后核对。'
    if (plan.action === 'add' || plan.action === 'edit') {
      listError.value = failure
      busy.value = false
      return
    }
  }
  await load(message, failure)
}

async function controlQueue(action: QueueAction, body: { queueId: number }) {
  if (busy.value || !mail.value) return
  busy.value = true
  try {
    await props.api(endpoint + '/mail/' + action, body)
  } catch (e) {
    if (e instanceof RequestError && e.status === 401) return
    await load('', e instanceof RequestError ? e.message : '无法确认操作结果，请核对队列状态。')
    return
  }
  await load({ pause: '已暂停发送。', resume: '已继续发送。', cancel: '已取消排队中的邮件。' }[action])
}

async function deleteContest() {
  if (busy.value || confirmation.value !== props.contest.name) return
  busy.value = true
  try {
    await props.api(endpoint + '/delete-event', { name: confirmation.value })
    emit('back')
  } catch (e) {
    deleteError.value = explain(e)
  } finally {
    busy.value = false
  }
}

function exportUnclaimed() {
  error.value = notice.value = ''
  try {
    const data = unclaimedCsv(visible.value)
    download(new Blob([data], { type: 'text/csv;charset=utf-8' }), 'unclaimed-' + props.contest.id + '.csv')
  } catch (e) {
    error.value = e instanceof Error ? e.message : '下载失败，请检查浏览器设置。'
  }
}
</script>

<template>
  <div class="row spread">
    <button @click="$emit('back')"><ArrowLeft />全部赛事</button>
    <div class="row">
      <button :disabled="busy" @click="load()"><RefreshCw />{{ tab === 'roster' ? '刷新名单' : '刷新状态' }}</button>
      <button v-if="tab === 'roster'" class="danger" :disabled="busy" @click="deleting = true; confirmation = deleteError = ''">删除赛事</button>
    </div>
  </div>
  <section class="card stack">
    <div class="row spread">
      <h1>{{ contest.name }}</h1>
      <button :disabled="busy" @click="editing = true"><Pencil />编辑赛事</button>
    </div>
    <p class="muted">{{ dateText(contest.startsAt) }} 至 {{ dateText(contest.endsAt) }}</p>
    <p v-if="contest.eventGroup" class="muted">赛事群　{{ contest.eventGroup }}</p>
    <nav class="event-tabs" aria-label="赛事详情">
      <button v-for="(label, key) in tabs" :key="key" :aria-pressed="tab === key" :disabled="busy"
        @click="changeTab(key)">{{ label }}</button>
    </nav>
    <template v-if="tab === 'roster'">
      <div class="metrics">
        <div>参赛选手<b>{{ stats.total }}</b></div>
        <div>已领取<b>{{ stats.claimed }}</b></div>
        <div>未领取<b>{{ stats.remaining }}</b></div>
        <div>领取率<b>{{ stats.rate }}</b></div>
      </div>
      <progress :max="stats.total || 1" :value="stats.claimed" aria-label="领取进度" />
    </template>
    <template v-else-if="mail">
      <div v-if="!mail.enabled" class="row spread setup-notice">
        <span>{{ mail.templateId ? '服务器发信配置不可用，请检查腾讯云 SES 凭据和发信地址。' : mailKinds[mail.kind] + '尚未填写模板 ID。' }}{{ list ? '可先整理名单。' : '' }}</span>
        <button @click="emit('templates')">去模板管理</button>
      </div>
      <template v-if="showSending">
        <form class="row mail-interval" @submit.prevent="updateInterval">
          <label class="row">本场共用发送间隔
            <input v-model.number="seconds" aria-label="发送间隔" type="number" inputmode="numeric" @input="notice = ''"
              min="1" max="3600" step="1" required :disabled="busy" /> 秒/封
          </label>
          <button :disabled="busy || !validInterval(seconds) || seconds === interval">保存间隔</button>
          <small v-if="!validInterval(seconds)" class="error">请输入 1 至 3600 的整数</small>
          <small v-else-if="seconds !== interval" class="muted">当前 {{ interval }} 秒/封</small>
        </form>
        <div class="row mail-filters" role="group" aria-label="筛选邮件状态">
          <button :aria-pressed="!filters.mail" @click="filters.mail = ''">全部<span class="badge">{{ members.length }}</span></button>
          <template v-for="(label, status) in mailFilters" :key="status">
            <button v-if="status in counts || filters.mail === status" :aria-pressed="filters.mail === status"
              @click="filters.mail = status">{{ label }}<span class="badge">{{ counts[status] ?? 0 }}</span></button>
          </template>
        </div>
      </template>
      <MailQueue v-if="showSending || counts.queued" :api="api" :contest="contest" :mail="mail" :busy="busy" @control="controlQueue" @sync="syncMail" />
    </template>
    <p v-else-if="!busy" class="error" role="alert">邮件状态加载失败，请刷新状态。</p>
  </section>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="notice" role="status">{{ notice }}</p>
  <section v-if="mail && list && !members.length && !busy && !error" class="card empty">
    <ListPlus />
    <h2>{{ listNames[list] }}为空</h2>
    <p>在选手名单中勾选选手，点击「加入名单」，{{ list === 'promotion' ? '统一填写下一场赛事名称' : '逐人填写奖项' }}。</p>
    <button class="primary" @click="changeTab('roster')">去选择选手</button>
  </section>
  <section v-else-if="tab === 'roster' || (list ? mail && members.length : mail?.enabled)" class="card roster-card">
    <RosterToolbar v-if="tab === 'roster'" v-model="filters" :options="options" :busy="busy" :chosen="chosen"
      :total="rows.length" :matched="visible.length" :remaining="remaining" @clear="selected.clear()" @operate="operate"
      @list="addToList" @credentials="exporting = true" @unclaimed="exportUnclaimed" @enroll="enrollment = { mode: $event }" />
    <div v-else class="stack toolbar">
      <div v-if="list" class="row spread">
        <h2>{{ listNames[list] }} <span class="badge">{{ members.length }} 人</span></h2>
        <button :disabled="busy" @click="changeTab('roster')"><ListPlus />从选手名单添加</button>
      </div>
      <div class="row spread">
        <div class="row">
          <label class="row">
            <input v-model="selectAll" type="checkbox" aria-label="全选当前筛选结果" :disabled="busy || !visible.length"
              :indeterminate="!!chosen.length && !selectAll" />
            全选 {{ visible.length }} 人
          </label>
          <span class="muted">已选 {{ chosen.length }} 人</span>
        </div>
        <div v-if="chosen.length" class="row">
          <button v-if="canRemove" class="danger" :disabled="busy" @click="manageEntry('remove')">移出名单</button>
          <template v-if="mail?.enabled">
            <button v-for="(label, mode) in mailActions" :key="mode" :class="{ primary: mode === 'send' }"
              :disabled="busy || chosen.length > mailBatchLimit || !chosen.every(row => canMail(mail!, row, mode))"
              @click="prepareMail(mode)">批量{{ label }}</button>
          </template>
        </div>
      </div>
      <div class="row roster-filters">
        <div class="search">
          <Search />
          <input v-model="filters.query" type="search" aria-label="搜索选手信息" placeholder="搜索姓名、学号、邮箱等" autocomplete="off" />
        </div>
        <select v-for="option in controls" :key="option.key" v-model="filters[option.key]" :aria-label="'筛选' + option.label">
          <option value="">全部{{ option.label }}</option>
          <option v-if="option.missing" :value="null">未填{{ option.label }}</option>
          <option v-for="value in option.values" :key="value" :value="value">{{ value }}</option>
        </select>
        <select v-if="tab === 'claim'" v-model="filters.status" aria-label="筛选状态">
          <option value="">兑换码状态</option>
          <option value="unclaimed">未领取</option>
          <option v-for="(label, status) in statuses" :key="status" :value="status">{{ label }}</option>
        </select>
        <button :aria-expanded="more" @click="more = !more">{{ more ? '收起筛选' : '更多筛选' }}</button>
        <button v-if="Object.values(filters).some(value => value !== '')" class="ghost" @click="filters = emptyFilters()">清除筛选</button>
      </div>
    </div>
    <div v-if="visible.length" class="table-card">
      <RosterTable v-model="selected" v-model:all="selectAll" :rows="visible" :busy="busy"
        :mail="mail" @edit="enrollment = { mode: 'single', person: $event }" @operate="operate" @mail="prepareMail" @entry="manageEntry" />
    </div>
    <p v-else class="empty">{{ busy ? '正在更新…' : rows.length ? '没有符合条件的选手' : '暂无选手' }}</p>
  </section>
  <Enrollment v-if="enrollment" v-bind="enrollment" :contest="contest" :api="api"
    @close="enrollment = undefined" @complete="filters = emptyFilters(); load($event)" />
  <CredentialExport v-if="exporting" :contest="contest" :api="api" :rows="rows" :chosen="chosen"
    @close="exporting = false" @complete="exporting = false; notice = $event" />
  <CredentialGenerator v-if="action?.mode === 'generate'" :people="action.people" :contest="contest" :api="api"
    @close="action = undefined" @complete="load" />
  <RosterAction v-else-if="action" :mode="action.mode" :people="action.people" :contest="contest" :api="api"
    @close="action = undefined" @complete="load" />
  <EventForm v-if="editing" :api="api" :contest="contest" @close="editing = false" @saved="eventSaved" />
  <MailComposer v-if="pendingMail" v-model="pendingMail" :contest="contest" :busy="busy" :selected-count="chosen.length" :error="listError"
    @close="pendingMail = undefined" @confirm="submitMail" />
  <Modal v-if="deleting" title="删除整场赛事" :busy="busy" @close="deleting = false">
    <p class="error">将永久删除此赛事及全部选手、比赛凭据和兑换码。操作无法恢复，也无法收回已领取的账号和密码。</p>
    <form class="stack" @submit.prevent="deleteContest">
      <label class="field">请输入完整赛事名「{{ contest.name }}」确认
        <input v-model="confirmation" autocomplete="off" required :disabled="busy" />
      </label>
      <p v-if="deleteError" class="error" role="alert">{{ deleteError }}</p>
      <div class="row end">
        <button type="button" :disabled="busy" @click="deleting = false">取消</button>
        <button class="danger" :disabled="busy || confirmation !== contest.name">永久删除赛事</button>
      </div>
    </form>
  </Modal>
</template>

<style scoped>
.setup-notice { padding: 12px 16px; border-radius: 10px; background: var(--muted) }
.empty button { margin-top: 18px }
</style>
