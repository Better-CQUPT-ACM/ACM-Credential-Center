<script setup lang="ts">
import { computed, reactive, ref, shallowRef } from 'vue'
import { Download, Upload } from '@lucide/vue'
import { type AdminApi, RequestError, TransferError, validStudentId } from './api'
import { hasPasswordSpace, passwordSpaceNotice } from './passwordSpaces'
import { download, importFields, importForm, importHeader, profile, profileChanges, profileColumns, requiredField, templateCsv,
  type Contest, type Participant, type Profile } from './roster'
import Modal from './Modal.vue'
import RosterTable from './RosterTable.vue'

interface ImportResult {
  count: number
  added: number
  updated: number
  unchanged: number
  emailChanges: number
  rows?: Profile[]
}

const props = defineProps<{ mode: 'file' | 'single'; person?: Participant; contest: Contest; api: AdminApi }>()
const emit = defineEmits<{ close: []; complete: [message: string] }>()
const title = props.person ? '编辑选手' : props.mode === 'single' ? '添加选手' : '从文件导入'
const fields: Partial<typeof importFields> = props.person ? profileColumns : importFields
const draft = reactive(profile(props.person ?? {}))
const changes = computed(() => props.person ? profileChanges(draft, props.person) : undefined)
const unchanged = computed(() => changes.value && !Object.keys(changes.value).length)
const file = ref<File>()
const overwrite = ref(false)
const preview = shallowRef<ImportResult>()
const spaceNotice = ref('')
const busy = ref(false)
const error = ref('')
const base = '/events/' + props.contest.id
const submitLabel = computed(() => {
  if (busy.value) return '处理中…'
  if (props.mode === 'single') return props.person ? '保存修改' : '确认添加'
  if (!preview.value) return '校验并预览'
  return preview.value.updated ? '确认导入并覆盖' : '确认导入'
})

function resetPreview() {
  preview.value = undefined
  spaceNotice.value = error.value = ''
}

function importSummary(result: ImportResult) {
  return `新增 ${result.added} 人，更新 ${result.updated} 人，未变 ${result.unchanged} 人`
}

function pick(files?: FileList | null) {
  if (busy.value) return
  resetPreview()
  file.value = undefined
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
  if (busy.value || unchanged.value) return
  error.value = ''
  busy.value = true
  try {
    if (props.person) {
      if (changes.value?.studentId !== undefined && !validStudentId(changes.value.studentId)) {
        error.value = '学号须为 1 至 64 个字符，不能包含空格或隐藏字符。'
        return
      }
      await props.api(base + '/participants/edit', { id: props.person.id, ...changes.value })
      emit('complete', '选手信息已保存。')
      return
    }
    if (props.mode === 'single') {
      const form = event.target as HTMLFormElement
      const values = Object.fromEntries(new FormData(form))
      form.querySelectorAll<HTMLInputElement>('input[type=password]').forEach(field => { field.value = '' })
      spaceNotice.value = ''
      await props.api(base + '/participants', values)
      emit('complete', '已添加 1 位选手。')
      return
    }
    if (!file.value) return
    const data = importForm(file.value, !preview.value, overwrite.value)
    const result = await props.api<ImportResult>(base + '/import', data)
    if (!preview.value) {
      preview.value = { ...result, rows: result.rows?.map(profile) }
      if (result.added) spaceNotice.value = await passwordSpaceNotice(file.value)
    } else emit('complete', '导入完成，' + importSummary(result) + '。')
  } catch (e) {
    if (e instanceof RequestError) error.value = e.message
    else if (e instanceof TransferError) error.value = '连接中断，请刷新名单核对结果，再决定是否重试。'
    else throw e
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal :busy="busy" :title="title"
    :class="preview ? 'import-dialog' : 'enroll-dialog'" @close="$emit('close')">
    <form class="stack" autocomplete="off" @submit.prevent="submit">
      <div v-if="mode === 'file'" class="row spread">
        <b>导入到「{{ contest.name }}」</b>
        <span v-if="preview" class="badge" role="status">共 {{ preview.count }} 人</span>
      </div>
      <p v-else class="muted">{{ contest.name }}</p>
      <div v-if="mode === 'single'" class="student-fields">
        <label v-for="(label, key) in fields" :key="key" class="field">
          <span>{{ label }}<small v-if="!requiredField(key, person)" class="muted">（选填）</small></span>
          <input v-if="key === 'password' || key === 'username'" type="password" :name="key"
            @input="key === 'password' && (spaceNotice = hasPasswordSpace(($event.target as HTMLInputElement).value) ? '密码包含空格，请核对。' : '')"
            :disabled="busy" :autocomplete="key === 'password' ? 'new-password' : 'off'" />
          <input v-else v-model="draft[key]" :name="key" :required="requiredField(key, person)" :disabled="busy"
            :spellcheck="false" autocapitalize="none" :type="key === 'email' ? 'email' : 'text'" />
          <small v-if="key === 'password' && spaceNotice" role="status" class="muted">{{ spaceNotice }}</small>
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
        <div class="field">
          <label class="row">
            <input v-model="overwrite" type="checkbox" :disabled="busy" @change="resetPreview" />
            覆盖本场同学号选手的报名资料
          </label>
          <p v-if="overwrite" class="muted">只更新非空的姓名、邮箱、类别、学院和考场号。保留原账号、密码、兑换码和领取记录。</p>
          <p v-else class="muted">只新增选手。如果本场已有相同学号，整批不会导入。</p>
        </div>
        <div v-if="!preview">
          <div class="row spread">
            <b>导入表头</b>
            <button type="button" @click="downloadTemplate"><Download />下载 CSV 模板</button>
          </div>
          <code class="template-header">{{ importHeader }}</code>
          <p class="muted">新增选手须填写姓名、学号和邮箱。<template v-if="overwrite">只更新考场时，可仅提供学号和考场号。</template></p>
        </div>
        <template v-else>
          <div class="row spread" role="status">
            <b>{{ importSummary(preview) }}</b>
            <span v-if="preview.rows?.length" class="muted">导入后的前 {{ preview.rows.length }} 行</span>
          </div>
          <p v-if="spaceNotice" role="status" class="muted">{{ spaceNotice }}</p>
          <RosterTable v-if="preview.rows?.length" :rows="preview.rows" />
        </template>
        <progress v-if="busy" aria-label="正在处理文件" />
      </template>
      <p v-if="person" class="muted">比赛账号、密码和领取状态保持不变。</p>
      <p v-if="changes?.studentId && person?.status === 'issued'">选手需使用新学号和原兑换码领取。</p>
      <p v-if="changes?.email || preview?.emailChanges">
        <b v-if="preview?.emailChanges">将修改 {{ preview.emailChanges }} 人的邮箱。</b>
        排队中的邮件将使用新邮箱，保存不会自动补发。若原码已误发，请换码后再发送。
      </p>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div class="row end dialog-actions">
        <button type="button" :disabled="busy" @click="$emit('close')">取消</button>
        <button class="primary" :disabled="busy || unchanged || (mode === 'file' && !file)">
          {{ submitLabel }}
        </button>
      </div>
    </form>
  </Modal>
</template>
