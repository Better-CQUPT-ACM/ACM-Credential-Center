<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { ArrowLeft, Download, FileUp, Pencil, RefreshCw, Search, UserPlus } from '@lucide/vue'
import { type AdminApi, explain, RequestError } from './api'
import { canMail, mailActions, mailBatchLimit, mailCounts, mailFilters, mailRequest, mailState, mailSubmission, retainMailSelection,
  saveInterval, validInterval,
  type MailAction, type MailPlan, type MailReport, type MailState, type QueueAction } from './mail'
import Enrollment from './Enrollment.vue'
import MailQueue from './MailQueue.vue'
import Modal from './Modal.vue'
import RosterAction from './RosterAction.vue'
import RosterTable from './RosterTable.vue'
import { dateText, download, eligible, emptyFilters, filterOptions, filterRoster, operations, participant, selectMatching,
  statuses, summary, unclaimedCsv, type Contest, type Operation, type Participant } from './roster'

const props = defineProps<{ api: AdminApi; contest: Contest }>()
const emit = defineEmits<{ back: [] }>()
const endpoint = '/events/' + props.contest.id
const eventGroup = ref(props.contest.eventGroup ?? '')
const groupAction = computed(() => eventGroup.value ? '修改赛事群' : '补填赛事群')
const groupDraft = ref<string>()
const groupError = ref('')
const tabs = { roster: '选手名单', mail: '邮件通知' }
const tab = ref<keyof typeof tabs>('roster')
const rows = shallowRef<Participant[]>([])
const mail = shallowRef<MailState>()
const counts = computed(() => mail.value ? mailCounts(mail.value, rows.value) : {})
const pendingMail = ref<MailPlan>()
const interval = ref(props.contest.mailIntervalSeconds ?? 3)
const seconds = ref<number | ''>(interval.value)
const stats = computed(() => summary(rows.value))
const filters = ref(emptyFilters())
const more = ref(false)
const options = computed(() => filterOptions(rows.value))
const controls = computed(() => options.value.filter(item => !item.more || more.value || filters.value[item.key] !== ''))
const visible = computed(() => filterRoster(rows.value, filters.value, mail.value))
const remaining = computed(() => visible.value.filter(row => row.status !== 'claimed').length)
const selected = ref(new Set<number>())
const chosen = computed(() => visible.value.filter(row => selected.value.has(row.id)))
const selectAll = computed({
  get: () => !!visible.value.length && chosen.value.length === visible.value.length,
  set: checked => { selected.value = selectMatching(visible.value, checked) },
})
const enrollment = ref<'file' | 'single'>()
const action = shallowRef<{ mode: Operation; people: Participant[] }>()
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
  if (mail.value !== previous || busy.value || tab.value !== 'mail') return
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
  const [roster, report] = await Promise.allSettled([
    props.api<Participant[]>(endpoint + '/participants').then(rows => rows.map(participant)),
    tab.value === 'mail' ? props.api<MailReport>(endpoint + '/mail').then(mailState) : undefined,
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

function changeTab(next: keyof typeof tabs) {
  if (busy.value || tab.value === next) return
  tab.value = next
  filters.value = emptyFilters()
  more.value = false
  seconds.value = interval.value
  mail.value = undefined
  load()
}

async function saveGroup() {
  const value = groupDraft.value
  if (busy.value || value === undefined || value === eventGroup.value) return
  busy.value = true
  groupError.value = ''
  try {
    const saved = await props.api<{ eventGroup: string }>(endpoint + '/group', { eventGroup: value })
    if (saved.eventGroup !== value) throw new Error()
    eventGroup.value = saved.eventGroup
    groupDraft.value = undefined
    notice.value = eventGroup.value ? '赛事群已保存。' : '赛事群已清空。'
  } catch (e) {
    groupError.value = e instanceof RequestError ? e.message : '无法确认保存结果，请重新进入赛事核对。'
  } finally {
    busy.value = false
  }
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
  busy.value = true
  let message = ''
  let failure = ''
  try {
    const { count } = await props.api<{ count: number }>(endpoint + '/mail/' + plan.action, body)
    if (count !== plan.body.ids.length) throw new Error()
    message = plan.action === 'refresh' ? '已提交投递查询。' : count + ' 封邮件已加入发送队列。'
  } catch (e) {
    if (e instanceof RequestError && e.status === 401) return
    failure = e instanceof RequestError && e.status < 500
      ? '操作未提交，请核对选手和邮件状态。' : '提交结果未知，请核对邮件状态后再操作。'
  }
  await load(message, failure)
}

async function controlQueue(action: QueueAction, body: { queueId: number }) {
  if (busy.value || tab.value !== 'mail') return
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
      <button :disabled="busy" @click="load()"><RefreshCw />{{ tab === 'mail' ? '刷新状态' : '刷新名单' }}</button>
      <button v-if="tab === 'roster'" class="danger" :disabled="busy" @click="deleting = true; confirmation = deleteError = ''">删除赛事</button>
    </div>
  </div>
  <section class="card stack">
    <h1>{{ contest.name }}</h1>
    <p class="muted">{{ dateText(contest.startsAt) }} 至 {{ dateText(contest.endsAt) }}</p>
    <div class="row">
      <p v-if="eventGroup" class="muted">赛事群　{{ eventGroup }}</p>
      <button :disabled="busy" @click="groupDraft = eventGroup; groupError = ''">
        <Pencil />{{ groupAction }}
      </button>
    </div>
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
      <div class="row spread">
        <form class="row mail-interval" @submit.prevent="updateInterval">
          <label class="row">发送间隔
            <input v-model.number="seconds" aria-label="发送间隔" type="number" inputmode="numeric" @input="notice = ''"
              min="1" max="3600" step="1" required :disabled="busy" /> 秒/封
          </label>
          <button :disabled="busy || !validInterval(seconds) || seconds === interval">保存间隔</button>
          <small v-if="!validInterval(seconds)" class="error">请输入 1 至 3600 的整数</small>
          <small v-else-if="seconds !== interval" class="muted">当前 {{ interval }} 秒/封</small>
        </form>
        <span class="muted">{{ mail.enabled ? '邮件通知已配置' : '邮件通知未配置' }}</span>
      </div>
      <MailQueue :api="api" :contest="contest" :mail="mail" :busy="busy" @control="controlQueue" @sync="syncMail" />
      <div class="row mail-filters" role="group" aria-label="筛选邮件状态">
        <button :aria-pressed="!filters.mail" @click="filters.mail = ''">全部<span class="badge">{{ rows.length }}</span></button>
        <template v-for="(label, status) in mailFilters" :key="status">
          <button v-if="status in counts || filters.mail === status" :aria-pressed="filters.mail === status"
            @click="filters.mail = status">{{ label }}<span class="badge">{{ counts[status] ?? 0 }}</span></button>
        </template>
      </div>
    </template>
    <p v-else-if="!busy" class="error" role="alert">邮件状态加载失败，请刷新状态。</p>
  </section>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="notice" role="status">{{ notice }}</p>
  <section v-if="tab === 'roster' || mail" class="card table-card">
    <div class="stack toolbar">
      <div class="row spread">
        <div class="row">
          <label v-if="mail?.enabled !== false" class="row">
            <input v-model="selectAll" type="checkbox" aria-label="全选当前筛选结果" :disabled="busy || !visible.length"
              :indeterminate="!!chosen.length && !selectAll" />
            全选 {{ visible.length }} 人
          </label>
          <span v-else>匹配 {{ visible.length }} 人</span>
          <span class="muted">全场 {{ rows.length }} 人<template v-if="mail?.enabled !== false"> · 已选 {{ chosen.length }} 人</template></span>
        </div>
        <div v-if="tab === 'roster'" class="row">
          <button :disabled="busy || !remaining" @click="exportUnclaimed"><Download />导出未领取邮箱（{{ remaining }} 人）</button>
          <button :disabled="busy" @click="enrollment = 'single'"><UserPlus />添加选手</button>
          <button class="primary" :disabled="busy" @click="enrollment = 'file'"><FileUp />批量导入</button>
        </div>
        <div v-else-if="mail?.enabled" class="row">
          <button v-for="(label, mode) in mailActions" :key="mode" :class="{ primary: mode === 'send' }"
            :disabled="busy || !chosen.length || chosen.length > mailBatchLimit || !chosen.every(row => canMail(mail!, row, mode))"
            @click="prepareMail(mode)">批量{{ label }}</button>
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
        <select v-model="filters.status" aria-label="筛选状态">
          <option value="">{{ tab === 'mail' ? '兑换码状态' : '全部状态' }}</option>
          <option value="unclaimed">未领取</option>
          <option v-for="(label, status) in statuses" :key="status" :value="status">{{ label }}</option>
        </select>
        <button :aria-expanded="more" @click="more = !more">{{ more ? '收起筛选' : '更多筛选' }}</button>
        <button v-if="Object.values(filters).some(value => value !== '')" class="ghost" @click="filters = emptyFilters()">清除筛选</button>
      </div>
      <div v-if="tab === 'roster' && chosen.length" class="row end">
        <button v-for="(label, mode) in operations" :key="mode"
          :class="{ primary: mode === 'issue', danger: mode === 'delete' }"
          :disabled="busy || !chosen.every(row => eligible(row, mode))" @click="operate(mode)">批量{{ label }}</button>
      </div>
    </div>
    <RosterTable v-if="visible.length" v-model="selected" :rows="visible" :busy="busy"
      :mail="mail" @operate="operate" @mail="prepareMail" />
    <p v-else class="empty">{{ busy ? '正在更新…' : rows.length ? '没有符合条件的选手' : '暂无选手' }}</p>
  </section>
  <Enrollment v-if="enrollment" :mode="enrollment" :contest="contest" :api="api"
    @close="enrollment = undefined" @complete="filters = emptyFilters(); load($event)" />
  <RosterAction v-if="action" v-bind="action" :contest="contest" :api="api"
    @close="action = undefined" @complete="load" />
  <Modal v-if="groupDraft !== undefined" :title="groupAction" :busy="busy" @close="groupDraft = undefined">
    <form class="stack" @submit.prevent="saveGroup">
      <label class="field">赛事群（选填）
        <input v-model.trim="groupDraft" placeholder="群号或入群链接" maxlength="256" :disabled="busy" />
      </label>
      <p class="muted">修改仅对后续兑换生效，无需重发兑换码。清空后，兑换页将隐藏赛事群。</p>
      <p v-if="groupError" class="error" role="alert">{{ groupError }}</p>
      <div class="row end">
        <button v-if="eventGroup" type="button" :disabled="busy || !groupDraft" @click="groupDraft = ''">清空</button>
        <button type="button" :disabled="busy" @click="groupDraft = undefined">取消</button>
        <button class="primary" :disabled="busy || groupDraft === eventGroup">{{ eventGroup && !groupDraft ? '确认清空' : '保存' }}</button>
      </div>
    </form>
  </Modal>
  <Modal v-if="pendingMail" :title="mailActions[pendingMail.action]" :busy="busy" @close="pendingMail = undefined">
    <p>向 {{ pendingMail.recipients }} 发送「{{ contest.name }}」的领取通知？</p>
    <template v-if="pendingMail.action === 'resend'">
      <p class="error">补发使用原兑换码，收件人可能重复收到邮件。</p>
      <label class="row">
        <input v-model="pendingMail.reviewed" type="checkbox" :disabled="busy" />已核对收件人，确认补发
      </label>
    </template>
    <div class="row end">
      <button :disabled="busy" @click="pendingMail = undefined">取消</button>
      <button class="primary" :disabled="busy || (pendingMail.action === 'resend' && !pendingMail.reviewed)" @click="submitMail(pendingMail)">
        {{ busy ? '提交中…' : pendingMail.action === 'resend' ? '确认补发' : '确认发送' }}
      </button>
    </div>
  </Modal>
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
