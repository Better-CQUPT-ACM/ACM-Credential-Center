<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { type AdminApi, RequestError, TransferError } from './api'
import { credentialState, download, type Contest, type Participant } from './roster'
import Modal from './Modal.vue'

const props = defineProps<{ contest: Contest; rows: Participant[]; chosen: Participant[]; api: AdminApi }>()
const emit = defineEmits<{ close: []; complete: [message: string] }>()
const all = ref(!props.chosen.length)
const people = computed(() => all.value ? props.rows : props.chosen)
const ready = computed(() => people.value.filter(row => credentialState(row) === 'complete'))
const busy = ref(false)
const error = ref('')
const controller = new AbortController()
onBeforeUnmount(() => controller.abort())

async function submit() {
  if (busy.value || !ready.value.length) return
  busy.value = true
  error.value = ''
  const body = all.value ? { all: true } : { ids: props.chosen.map(row => row.id) }
  try {
    const file = await props.api<Blob>('/events/' + props.contest.id + '/credentials/export', body, 'xlsx', controller.signal)
    download(file, 'credentials-' + props.contest.id + '.xlsx')
    emit('complete', '已导出账号密码，请妥善保管文件。')
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') return
    if (e instanceof RequestError) error.value = e.message
    else if (e instanceof TransferError) error.value = '下载中断，请检查网络。'
    else throw e
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal title="导出账号密码" :busy="busy" @close="$emit('close')">
    <p>{{ contest.name }}</p>
    <div class="row">
      <button :class="{primary: !all}" :disabled="busy || !chosen.length" @click="all = false">已选 {{ chosen.length }} 人</button>
      <button :class="{primary: all}" :disabled="busy" @click="all = true">全场 {{ rows.length }} 人</button>
    </div>
    <p>可导出 {{ ready.length }} 人，含已领取 {{ ready.filter(row => row.status === 'claimed').length }} 人。跳过账号密码不全的 {{ people.length - ready.length }} 人。</p>
    <p class="error">文件包含姓名、学号、邮箱、账号和明文密码。请妥善保管，用完及时删除。</p>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <div class="row end">
      <button :disabled="busy" @click="$emit('close')">取消</button>
      <button class="primary" :disabled="busy || !ready.length" @click="submit">{{ busy ? '导出中…' : '确认导出 XLSX' }}</button>
    </div>
  </Modal>
</template>
