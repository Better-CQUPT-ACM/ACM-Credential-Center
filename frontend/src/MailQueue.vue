<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Pause, Play, Square } from '@lucide/vue'
import type { AdminApi } from './api'
import { mailPollDelay, mailProgressPath, mailState, processedPercent, queueRequest,
  type CancelPlan, type MailReport, type MailState, type QueueAction } from './mail'
import type { Contest } from './roster'
import Modal from './Modal.vue'

const props = defineProps<{ api: AdminApi; contest: Contest; mail: MailState; busy: boolean }>()
const emit = defineEmits<{
  control: [action: QueueAction, body: { queueId: number }]
  sync: [previous: MailState, next: MailState]
}>()
const queue = computed(() => props.mail.queue)
const cancel = ref<CancelPlan>()
const visible = ref(!document.hidden)
const failed = ref(false)
const active = computed(() => queue.value.queued > 0 || queue.value.sending > 0)
const stale = computed(() => cancel.value && (cancel.value.id !== queue.value.id ||
  queue.value.queued === 0 || queue.value.queued > cancel.value.count))

function visibility() { visible.value = !document.hidden }
document.addEventListener('visibilitychange', visibility)
onBeforeUnmount(() => document.removeEventListener('visibilitychange', visibility))

// 只读本地投递快照。变更后使用新游标重新计时，204 时沿用原游标。
watch([() => props.mail, () => visible.value && !props.busy], ([state, polling], _, cleanup) => {
  const delay = mailPollDelay(state)
  failed.value = false
  if (!polling || !delay) return
  const path = mailProgressPath(props.contest.id, state.cursor, state.kind)
  const controller = new AbortController()
  const { signal } = controller
  async function poll() {
    try {
      const report = await props.api<MailReport | undefined>(path, undefined, undefined, signal)
      if (signal.aborted) return
      failed.value = false
      if (report) {
        emit('sync', state, mailState(report, state.kind))
        return
      }
    } catch {
      if (signal.aborted) return
      failed.value = true
    }
    timer = window.setTimeout(poll, failed.value ? 12000 : delay)
  }
  let timer = window.setTimeout(poll, delay)
  cleanup(() => {
    window.clearTimeout(timer)
    controller.abort()
  })
}, { immediate: true })

function control(action: QueueAction) {
  if (props.busy) return
  const body = queueRequest(queue.value, action, cancel.value)
  if (!body) return
  cancel.value = undefined
  emit('control', action, body)
}
</script>

<template>
  <section v-if="queue.total" class="mail-progress" aria-label="本轮邮件进度">
    <p class="muted">本场所有通知共用队列。暂停、继续和取消会影响全部类型的邮件。</p>
    <div class="row spread">
      <div class="row">
        <strong>本轮已处理 {{ queue.processed }} / {{ queue.total }}（{{ processedPercent(queue) }}%）</strong>
        <span class="muted">排队中 {{ queue.queued }} · 发送中 {{ queue.sending }}</span>
        <span v-if="queue.cancelled" class="muted">已取消 {{ queue.cancelled }}</span>
        <span v-if="queue.paused && queue.queued" class="badge">已暂停</span>
        <span v-else-if="!active" class="badge">已结束</span>
      </div>
      <div v-if="queue.queued" class="row">
        <button v-if="queue.paused" :disabled="busy" @click="control('resume')"><Play />继续发送</button>
        <button v-else :disabled="busy" @click="control('pause')"><Pause />暂停发送</button>
        <button class="danger" :disabled="busy" @click="cancel = { id: queue.id, count: queue.queued, reviewed: false }">
          <Square />取消发送
        </button>
      </div>
    </div>
    <progress :max="queue.total" :value="queue.processed" aria-label="邮件处理进度" />
  </section>
  <small v-if="failed" class="error" role="status">邮件状态更新失败，稍后自动重试。</small>
  <Modal v-if="cancel" title="取消发送" :busy="busy" @close="cancel = undefined">
    <p>当前赛事「{{ contest.name }}」有 {{ cancel.count }} 封邮件待发送。取消范围包括本场全部类型的通知，不受名单筛选影响。</p>
    <p class="error">仅取消仍在排队的邮件。发送中或已提交腾讯云 SES 的邮件无法撤回。</p>
    <p v-if="stale" class="error" role="alert">队列已变化，请关闭后重新核对。</p>
    <label v-else class="row">
      <input v-model="cancel.reviewed" type="checkbox" :disabled="busy" />已核对数量，确认取消待发邮件
    </label>
    <div class="row end">
      <button :disabled="busy" @click="cancel = undefined">返回</button>
      <button class="danger" :disabled="busy || stale || !cancel.reviewed" @click="control('cancel')">确认取消发送</button>
    </div>
  </Modal>
</template>
