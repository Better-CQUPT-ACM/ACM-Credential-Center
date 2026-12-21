<script setup lang="ts">
import { computed, ref } from 'vue'
import { type AdminApi, explain } from './api'
import { contestChanges, contestDraft, contestPayload, type Contest, type ContestDetails } from './roster'
import EventFields from './EventFields.vue'
import Modal from './Modal.vue'

const props = defineProps<{ api: AdminApi; contest?: Contest }>()
const emit = defineEmits<{ close: []; saved: [details: ContestDetails] }>()
const original = props.contest ? contestDraft(props.contest) : undefined
const draft = ref(contestDraft(props.contest))
const unchanged = computed(() => !Object.keys(contestChanges(draft.value, original)).length)
const busy = ref(false)
const error = ref('')

async function save() {
  if (busy.value || unchanged.value) return
  const body = contestPayload(draft.value, props.contest)
  if (!body) {
    error.value = '请填写赛事名称，并确保截止时间晚于开始时间。'
    return
  }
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
      <EventFields v-model="draft" :busy="busy" :clearable="!!contest?.eventGroup" />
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
