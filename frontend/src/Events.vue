<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { ArrowUpRight, CalendarDays, Plus, RefreshCw } from '@lucide/vue'
import { type AdminApi, explain } from './api'
import { dateText, windowStatus, type Contest } from './roster'
import EventDetail from './EventDetail.vue'
import EventForm from './EventForm.vue'

const props = defineProps<{ api: AdminApi }>()
defineEmits<{ templates: [] }>()
const contests = ref<Contest[]>([])
const active = ref<Contest>()
const creating = ref(false)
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
</script>

<template>
  <EventDetail v-if="active" :api="api" :contest="active" @updated="Object.assign(active, $event)" @back="overview" @templates="$emit('templates')" />
  <template v-else>
    <div class="row spread">
      <h1>赛事与选手</h1>
      <div class="row">
        <button class="icon-btn" :disabled="busy" aria-label="刷新赛事" title="刷新" @click="overview"><RefreshCw /></button>
        <button class="primary" :disabled="busy" @click="creating = true"><Plus />新建赛事</button>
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
    <EventForm v-if="creating" :api="api" @close="creating = false" @saved="creating = false; overview()" />
  </template>
</template>
