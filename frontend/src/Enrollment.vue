<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import { Download, Upload } from '@lucide/vue'
import { type AdminApi, RequestError } from './api'
import { download, importFields, importHeader, profile, requiredField, templateCsv, type Contest, type Profile } from './roster'
import Modal from './Modal.vue'
import RosterTable from './RosterTable.vue'

const props = defineProps<{ mode: 'file' | 'single'; contest: Contest; api: AdminApi }>()
const emit = defineEmits<{ close: []; complete: [message: string] }>()
const file = ref<File>()
const preview = shallowRef<{ count: number; rows: Profile[] }>()
const busy = ref(false)
const error = ref('')
const base = '/events/' + props.contest.id

function pick(files?: FileList | null) {
  if (busy.value) return
  preview.value = file.value = undefined
  error.value = ''
  if (!files?.length) return
  const first = files[0]
  if (files.length !== 1 || !/\.(csv|xlsx)$/i.test(first.name) || !first.size || first.size > 5 * 1024 * 1024) {
    error.value = '请选择一个非空的 CSV 或 XLSX 文件，大小不超过 5 MiB。'
    return
  }
  file.value = first
}

function downloadTemplate() {
  download(new Blob([templateCsv], { type: 'text/csv;charset=utf-8' }), '选手导入模板.csv')
}

async function submit(event: Event) {
  if (busy.value) return
  error.value = ''
  busy.value = true
  try {
    if (props.mode === 'single') {
      const form = event.target as HTMLFormElement
      const values = Object.fromEntries(new FormData(form))
      form.querySelectorAll<HTMLInputElement>('input[type=password]').forEach(field => { field.value = '' })
      await props.api(base + '/participants', values)
      emit('complete', '已添加 1 位选手。')
      return
    }
    if (!file.value) return
    const data = new FormData()
    data.set('file', file.value)
    data.set('preview', String(!preview.value))
    const { count, rows } = await props.api<{ count: number; rows?: Profile[] }>(base + '/import', data)
    if (!preview.value) preview.value = { count, rows: rows?.map(profile) ?? [] }
    else emit('complete', '已导入 ' + count + ' 位选手。')
  } catch (e) {
    error.value = e instanceof RequestError ? e.message : '连接中断，请刷新名单核对结果，再决定是否重试。'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal :busy="busy" :title="mode === 'single' ? '添加选手' : '批量导入选手'"
    :class="preview ? 'import-dialog' : 'enroll-dialog'" @close="$emit('close')">
    <form class="stack" autocomplete="off" @submit.prevent="submit">
      <p class="muted">{{ contest.name }}</p>
      <div v-if="mode === 'single'" class="student-fields">
        <label v-for="(label, key) in importFields" :key="key" class="field">
          <span>{{ label }}<small v-if="!requiredField(key)" class="muted">（选填）</small></span>
          <input :name="key" :required="requiredField(key)" :disabled="busy" :spellcheck="false"
            :autocomplete="key === 'password' ? 'new-password' : 'off'"
            :type="key === 'password' || key === 'username' ? 'password' : key === 'email' ? 'email' : 'text'" />
        </label>
      </div>
      <template v-else>
        <label class="drop-file" @dragover.prevent @drop.prevent="pick($event.dataTransfer?.files)">
          <Upload />
          <b>{{ file ? file.name : '选择文件或拖入名单' }}</b>
          <span class="muted">{{ file ? Math.ceil(file.size / 1024) + ' KiB · 点击可更换文件' : 'UTF-8 CSV 或单工作表 XLSX，最多 5 MiB、5000 人' }}</span>
          <input type="file" accept=".csv,.xlsx" aria-label="选择名单文件" :disabled="busy"
            @change="pick(($event.target as HTMLInputElement).files)" />
        </label>
        <div v-if="!preview">
          <div class="row spread">
            <b>导入表头</b>
            <button type="button" @click="downloadTemplate"><Download />下载 CSV 模板</button>
          </div>
          <code class="template-header">{{ importHeader }}</code>
          <p>姓名、学号、邮箱、账户和密码必填。类别、学院、考场号可省列或留空。</p>
          <p class="muted">学号、账户和密码请用文本格式，保留前导零。</p>
        </div>
        <template v-else>
          <p role="status">共 {{ preview.count }} 位选手<span v-if="preview.rows.length">，预览前 {{ preview.rows.length }} 行</span>。</p>
          <RosterTable v-if="preview.rows.length" :rows="preview.rows" />
        </template>
        <progress v-if="busy" aria-label="正在处理文件" />
      </template>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div class="row end">
        <button type="button" :disabled="busy" @click="$emit('close')">取消</button>
        <button class="primary" :disabled="busy || (mode === 'file' && !file)">
          {{ busy ? '处理中…' : mode === 'single' ? '确认添加' : preview ? '确认导入' : '校验并预览' }}
        </button>
      </div>
    </form>
  </Modal>
</template>
