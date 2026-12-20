<script setup lang="ts">
import { onBeforeUnmount, ref, shallowRef } from 'vue'
import { Check, Copy, Download } from '@lucide/vue'
import { type AdminApi, RequestError, TransferError, validStudentId } from './api'
import { CodeFileError, download, operations, parseCodes, type Contest, type Operation, type Participant } from './roster'
import Modal from './Modal.vue'

const props = defineProps<{ mode: Exclude<Operation, 'generate'>; people: Participant[]; contest: Contest; api: AdminApi }>()
const emit = defineEmits<{ close: []; complete: [message: string] }>()
const busy = ref(false)
const error = ref('')
const title = { issue: '签发兑换码', export: '导出原兑换码', reissue: '更换兑换码', revoke: '撤销兑换码', delete: '删除选手', 'student-id': '补录学号' }[props.mode]
const studentId = ref('')
const count = props.people.length
const filename = 'codes-' + props.contest.id + '.csv'
const result = shallowRef<{ file: Blob; codes: ReturnType<typeof parseCodes> }>()
const copied = ref<number>()
let active = true
onBeforeUnmount(() => {
  active = false
  result.value = undefined
})

function close() {
  if (result.value) emit('complete', '已签发 ' + count + ' 个兑换码。')
  else emit('close')
}

async function copy(id: number, code: string) {
  error.value = ''
  if (!navigator.clipboard) {
    error.value = '当前环境无法访问剪贴板，请手动复制。'
    return
  }
  try {
    await navigator.clipboard.writeText(code)
    copied.value = id
  } catch (e) {
    if (!(e instanceof DOMException && e.name === 'NotAllowedError')) throw e
    error.value = '无法访问剪贴板，请手动复制。'
  }
}

async function confirm() {
  if (busy.value || result.value) return
  busy.value = true
  error.value = ''
  const path = '/events/' + props.contest.id + '/' + props.mode
  try {
    if (props.mode === 'student-id') {
      if (!validStudentId(studentId.value.trim())) {
        error.value = '学号须为 1 至 64 个字符，不能包含空格或隐藏字符。'
        return
      }
      await props.api(path, { id: props.people[0].id, studentId: studentId.value })
      emit('complete', '学号已补录。')
      return
    }
    const body = { ids: props.people.map(row => row.id) }
    if (props.mode === 'delete' || props.mode === 'revoke') {
      await props.api(path, body)
      emit('complete', props.mode === 'delete' ? '已删除 ' + count + ' 位选手。' : '已撤销 ' + count + ' 个兑换码。')
    } else {
      const file = await props.api<Blob>(path, body, 'csv')
      if (!active) return
      if (props.mode === 'export') {
        download(file, filename)
        emit('complete', '已导出 ' + count + ' 个兑换码。')
        return
      }
      const csv = await file.text().catch(e => {
        if (e instanceof DOMException && e.name === 'NotReadableError') throw new CodeFileError('无法读取兑换码文件')
        throw e
      })
      if (active) result.value = { file, codes: parseCodes(csv, props.people) }
    }
  } catch (e) {
    if (e instanceof RequestError) error.value = e.message
    else if (e instanceof TransferError) error.value = '无法确认操作结果，请关闭窗口并刷新名单核对状态。'
    else if (e instanceof CodeFileError) {
      if (active) emit('complete', e.message + '，请核对刷新后的名单，选择已签发的选手重新导出。')
    } else throw e
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal v-if="result" title="兑换码已签发" class="codes-dialog" :busy="false" @close="close">
    <p>共 {{ count }} 个，关闭后仅可导出有效码。</p>
    <ul class="codes">
      <li v-for="row in result.codes" :key="row.id">
        <b>{{ row.studentId }} · {{ row.email }}</b>
        <div class="secret">
          <code>{{ row.code }}</code>
          <button class="ghost" :aria-label="'复制 ' + row.studentId + ' 的兑换码'" @click="copy(row.id, row.code)">
            <Check v-if="copied === row.id" /><Copy v-else />{{ copied === row.id ? '已复制' : '复制' }}
          </button>
        </div>
      </li>
    </ul>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <div class="row end">
      <button @click="close">关闭并清除</button>
      <button class="primary" @click="download(result.file, filename)"><Download />导出 CSV</button>
    </div>
  </Modal>
  <Modal v-else :title="title" :busy="busy" @close="close">
    <p>赛事「{{ contest.name }}」 · {{ count === 1 ? [people[0].studentId, people[0].email].filter(Boolean).join(' · ') : '已选 ' + count + ' 位选手' }}</p>
    <template v-if="mode === 'student-id'">
      <label class="field">学号<input v-model="studentId" type="text" autocomplete="off" autocapitalize="none" :spellcheck="false"
        :disabled="busy" required /></label>
      <p class="error">请核对学号，选手将使用补录的学号和原有效码领取。</p>
    </template>
    <p v-else-if="mode === 'delete'" class="error">选手和凭据将永久删除，未领取的码立即失效。已领账号和密码无法收回。</p>
    <p v-else-if="mode === 'revoke'">原码立即失效，选手资料保留。</p>
    <p v-else-if="mode === 'export'">下载原码 CSV，原码继续有效。</p>
    <template v-else>
      <p v-if="mode === 'reissue'" class="error">原码将立即失效。</p>
      <p>兑换码仅显示一次，之后仅可导出。</p>
    </template>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <div class="row end">
      <button :disabled="busy" @click="$emit('close')">取消</button>
      <button :class="mode === 'delete' ? 'danger' : 'primary'" :disabled="busy || (mode === 'student-id' && !studentId)" @click="confirm">
        {{ busy ? '处理中…' : mode === 'student-id' ? '确认补录' : '确认' + operations[mode] }}
      </button>
    </div>
  </Modal>
</template>
