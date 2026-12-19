<script setup lang="ts">
import { ref, watch } from 'vue'
import { RefreshCw, Trash2 } from '@lucide/vue'
import { type AdminApi, auditPath, deleteAudit, explain } from './api'
import { dateText } from './roster'
import Modal from './Modal.vue'

interface Entry {
  id: number
  action: string
  target: string
  result: string
  createdAt: string
}

const props = defineProps<{ api: AdminApi }>()
const entries = ref<Entry[]>([])
const selected = ref(new Set<number>())
const pending = ref<Entry[]>([])
const startDate = ref('')
const endDate = ref('')
const error = ref('')
const notice = ref('')
const busy = ref(false)
let version = 0

async function load(message = '') {
  const current = ++version
  busy.value = true
  selected.value.clear()
  pending.value = []
  entries.value = []
  error.value = ''
  notice.value = message
  try {
    const rows = await props.api<Entry[]>(auditPath(startDate.value, endDate.value))
    if (current === version) entries.value = rows
  } catch (e) {
    if (current === version) error.value = explain(e)
  } finally {
    if (current === version) busy.value = false
  }
}
watch([startDate, endDate], () => load(), { immediate: true })

function selectAll(event: Event) {
  selected.value = new Set((event.target as HTMLInputElement).checked ? entries.value.map(item => item.id) : [])
}

async function confirmDelete() {
  if (busy.value || !pending.value.length) return
  busy.value = true
  notice.value = ''
  const ids = pending.value.map(item => item.id)
  try {
    await deleteAudit(props.api, ids)
  } catch (e) {
    error.value = explain(e)
    busy.value = false
    selected.value.clear()
    pending.value = []
    return
  }
  await load('已删除 ' + ids.length + ' 条日志。')
}
</script>

<template>
  <div class="row spread">
    <h1>审计日志</h1>
    <div class="row">
      <button :disabled="busy" @click="load()"><RefreshCw />刷新</button>
      <button class="danger" :disabled="busy || !selected.size" aria-label="删除所选"
        @click="pending = entries.filter(item => selected.has(item.id))">
        <Trash2 />删除所选<span v-if="selected.size">（{{ selected.size }}）</span>
      </button>
    </div>
  </div>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="notice" role="status">{{ notice }}</p>
  <section class="card table-card">
    <div class="toolbar audit-dates">
      <label>开始日期<input v-model="startDate" type="date" /></label>
      <label>结束日期<input v-model="endDate" type="date" /></label>
      <button class="ghost" :disabled="!startDate && !endDate" @click="startDate = endDate = ''">清空日期</button>
      <small v-if="entries.length === 200" class="muted">仅显示最近 200 条</small>
    </div>
    <div v-if="!entries.length && !error" class="empty">{{ busy ? '正在加载…' : '暂无操作记录' }}</div>
    <table v-if="entries.length" class="roster" aria-label="审计日志">
      <thead>
        <tr>
          <th class="row-select">
            <label>
              <input type="checkbox" aria-label="全选当前日志" :disabled="busy"
                :checked="selected.size === entries.length" :indeterminate="!!selected.size && selected.size < entries.length"
                @change="selectAll" />
              <span>全选当前日志</span>
            </label>
          </th>
          <th>时间</th><th>操作</th><th>对象</th><th>结果</th><th>管理</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in entries" :key="item.id">
          <td class="row-select">
            <input v-model="selected" :value="item.id" type="checkbox" :aria-label="'选择日志 #' + item.id" :disabled="busy" />
          </td>
          <td data-label="时间">{{ dateText(item.createdAt) }}</td>
          <td data-label="操作">{{ item.action }}</td>
          <td data-label="对象">{{ item.target }}</td>
          <td data-label="结果" :class="{ error: item.result === '失败' }">{{ item.result }}</td>
          <td class="row-actions">
            <button class="ghost danger" :aria-label="'删除日志 #' + item.id" :disabled="busy" @click="pending = [item]">删除</button>
          </td>
        </tr>
      </tbody>
    </table>
  </section>
  <Modal v-if="pending.length" title="删除审计日志" :busy="busy" @close="pending = []">
    <p v-if="pending.length === 1">{{ dateText(pending[0].createdAt) }} · {{ pending[0].action }} · {{ pending[0].target }}</p>
    <p>将永久删除 {{ pending.length }} 条日志，无法恢复。</p>
    <div class="row end">
      <button :disabled="busy" @click="pending = []">取消</button>
      <button class="danger" :disabled="busy" @click="confirmDelete">{{ busy ? '删除中…' : '确认删除' }}</button>
    </div>
  </Modal>
</template>
