<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { ArrowUpRight, CalendarDays, Plus, RefreshCw } from '@lucide/vue'
import { type AdminApi, explain } from './api'
import { dateText, windowStatus, type Contest } from './roster'
import EventDetail from './EventDetail.vue'
import Modal from './Modal.vue'

const props = defineProps<{ api: AdminApi }>()
const contests = ref<Contest[]>([])
const active = ref<Contest>()
const creating = ref(false)
const emptyDraft = { name: '', eventGroup: '', startsAt: '', endsAt: '' }
const draft = ref({ ...emptyDraft })
const busy = ref(false)
const error = ref('')
const now = ref(Date.now())
const timer = window.setInterval(() => { now.value = Date.now() }, 30_000)
onUnmounted(() => clearInterval(timer))

async function overview() {
  active.value = undefined
  error.value = ''
  busy.value = true
  try {
    contests.value = await props.api<Contest[]>('/events')
    now.value = Date.now()
  } catch (e) {
    error.value = explain(e)
  } finally {
    busy.value = false
  }
}
onMounted(overview)

async function createContest() {
  if (busy.value) return
  const { name, eventGroup, startsAt, endsAt } = draft.value
  const start = new Date(startsAt)
  const end = new Date(endsAt)
  if (!name.trim() || !(start < end)) {
    error.value = '请填写赛事名称，并确保截止时间晚于开始时间。'
    return
  }
  busy.value = true
  error.value = ''
  try {
    await props.api('/events', { name: name.trim(), eventGroup, startsAt: start.toISOString(), endsAt: end.toISOString() })
    creating.value = false
    await overview()
  } catch (e) {
    error.value = explain(e)
  } finally {
    busy.value = false
  }
}

function newContest() {
  draft.value = { ...emptyDraft }
  error.value = ''
  creating.value = true
}
</script>

<template>
  <EventDetail v-if="active" :api="api" :contest="active" @back="overview" />
  <template v-else>
    <div class="row spread">
      <h1>赛事与选手</h1>
      <div class="row">
        <button class="icon-btn" :disabled="busy" aria-label="刷新赛事" title="刷新" @click="overview"><RefreshCw /></button>
        <button class="primary" :disabled="busy" @click="newContest"><Plus />新建赛事</button>
      </div>
    </div>
    <p v-if="error && !creating" class="error" role="alert">{{ error }}</p>
    <section v-if="!contests.length" class="card empty">
      <CalendarDays />
      <h2>{{ busy ? '正在加载赛事…' : '暂无赛事' }}</h2>
    </section>
    <div v-else class="contest-grid">
      <button v-for="contest in contests" :key="contest.id" class="card contest-card" :disabled="busy" @click="active = contest">
        <span class="row spread">
          <span class="badge" :class="{ claimed: windowStatus(contest, now) === '领取中' }">{{ windowStatus(contest, now) }}</span>
          <ArrowUpRight />
        </span>
        <strong>{{ contest.name }}</strong>
        <span class="muted"><CalendarDays />{{ dateText(contest.startsAt) }} 至 {{ dateText(contest.endsAt) }}</span>
        <span class="row spread"><span>共 {{ contest.total }} 人</span><span>已领取 {{ contest.claimed }} 人</span></span>
        <progress :max="contest.total || 1" :value="contest.claimed" aria-label="领取进度" />
      </button>
    </div>
    <Modal v-if="creating" title="新建赛事" :busy="busy" @close="creating = false; error = ''">
      <form class="stack" @submit.prevent="createContest">
        <label class="field">赛事名称<input v-model.trim="draft.name" required maxlength="100" :disabled="busy" /></label>
        <label class="field">赛事群（选填）
          <input v-model.trim="draft.eventGroup" placeholder="群号或入群链接，领取成功后显示" maxlength="256" :disabled="busy" />
        </label>
        <label class="field">开始领取<input v-model="draft.startsAt" type="datetime-local" required :disabled="busy" /></label>
        <label class="field">截止领取<input v-model="draft.endsAt" type="datetime-local" required :disabled="busy" /></label>
        <p v-if="error" role="alert" class="error">{{ error }}</p>
        <button class="primary" :disabled="busy">{{ busy ? '创建中…' : '创建赛事' }}</button>
      </form>
    </Modal>
  </template>
</template>
