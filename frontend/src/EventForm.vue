<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { type AdminApi, explain } from './api'
import { contestChanges, contestDraft, type Contest, type ContestDetails } from './roster'
import Modal from './Modal.vue'

const props = defineProps<{ api: AdminApi; contest?: Contest }>()
const emit = defineEmits<{ close: []; saved: [details: ContestDetails] }>()
const original = props.contest ? contestDraft(props.contest) : undefined
const draft = reactive(original ? { ...original } : contestDraft())
const changes = computed(() => contestChanges(draft, original))
const unchanged = computed(() => !Object.keys(changes.value).length)
const busy = ref(false)
const error = ref('')

async function save() {
  if (busy.value || unchanged.value) return
  const body = { ...changes.value }
  const start = new Date(body.startsAt ?? props.contest?.startsAt ?? '')
  const end = new Date(body.endsAt ?? props.contest?.endsAt ?? '')
  if (!draft.name || !(start < end)) {
    error.value = '请填写赛事名称，并确保截止时间晚于开始时间。'
    return
  }
  if (body.startsAt !== undefined) body.startsAt = start.toISOString()
  if (body.endsAt !== undefined) body.endsAt = end.toISOString()
  busy.value = true
  error.value = ''
  try {
    const path = props.contest ? '/events/' + props.contest.id + '/edit' : '/events'
    const saved = await props.api<ContestDetails>(path, body)
    emit('saved', { ...saved, eventGroup: saved.eventGroup ?? '' })
  } catch (e) {
    error.value = explain(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal :title="contest ? '编辑赛事' : '新建赛事'" :busy="busy" @close="emit('close')">
    <form class="stack" @submit.prevent="save">
      <label class="field">赛事名称<input v-model.trim="draft.name" required maxlength="100" :disabled="busy" /></label>
      <div class="field">
        <label for="event-group">赛事群（选填）</label>
        <div class="row">
          <input id="event-group" v-model.trim="draft.eventGroup" placeholder="群号或入群链接，领取成功后显示" maxlength="256" :disabled="busy" />
          <button v-if="contest?.eventGroup" type="button" :disabled="busy || !draft.eventGroup" @click="draft.eventGroup = ''">清空</button>
        </div>
      </div>
      <label class="field">开始领取<input v-model="draft.startsAt" type="datetime-local" step="any" required :disabled="busy" /></label>
      <label class="field">截止领取<input v-model="draft.endsAt" type="datetime-local" step="any" required :disabled="busy" /></label>
      <p v-if="contest" class="muted">未领取且未撤销的兑换码按新时段生效。已发送的邮件不会自动更新。</p>
      <p v-if="contest?.eventGroup && !draft.eventGroup" role="status">保存后将清空赛事群。</p>
      <p v-if="error" role="alert" class="error">{{ error }}</p>
      <div class="row end">
        <button type="button" :disabled="busy" @click="emit('close')">取消</button>
        <button class="primary" :disabled="busy || unchanged">{{ busy ? '保存中…' : contest ? '保存修改' : '创建赛事' }}</button>
      </div>
    </form>
  </Modal>
</template>

<style scoped>
#event-group { flex: 1 }
</style>
