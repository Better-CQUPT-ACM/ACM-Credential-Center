<script setup lang="ts">
import { computed, ref } from 'vue'
import { Info } from '@lucide/vue'
import { awardBatch, awardSummary, invalidMailDetail, mailKinds, validMailDetail, type MailPlan } from './mail'
import type { Contest } from './roster'
import Modal from './Modal.vue'

defineProps<{ contest: Contest; busy: boolean; selectedCount: number; error: string }>()
defineEmits<{ close: []; confirm: [plan: MailPlan] }>()
const plan = defineModel<MailPlan>({ required: true })
const action = computed(() => plan.value.action)
const writing = computed(() => action.value === 'add' || action.value === 'edit')
const promotion = computed(() => plan.value.kind === 'promotion')
const listName = computed(() => promotion.value ? '晋级名单' : '获奖名单')
const detailLabel = computed(() => promotion.value ? '下一场赛事名称' : '奖项')
const title = computed(() => {
  switch (action.value) {
    case 'add': return '加入' + listName.value
    case 'edit': return '编辑' + detailLabel.value
    case 'remove': return '移出' + listName.value
    default: return (action.value === 'resend' ? '补发' : '发送') + mailKinds[plan.value.kind]
  }
})
const buttons = { add: '确认加入', edit: '保存修改', remove: '确认移出', send: '确认发送', resend: '确认补发', refresh: '查询投递' }
const list = ref<HTMLUListElement>()
const initialDetail = plan.value.recipients[0].detail
const unchanged = computed(() => action.value === 'edit' &&
  (promotion.value ? plan.value.nextEventName : plan.value.recipients[0].detail).trim() === initialDetail)
const byStudent = ref(false)
const draft = ref('')
const batch = computed(() => draft.value ? awardBatch(plan.value.recipients, draft.value, byStudent.value) : undefined)
const awards = computed(() => plan.value.kind === 'award' && action.value !== 'remove'
  ? awardSummary(plan.value.recipients) : undefined)
const ready = computed(() => {
  if (writing.value) return promotion.value ? validMailDetail(plan.value.nextEventName) : !batch.value && awards.value?.first === -1
  return action.value !== 'resend' || plan.value.reviewed
})

function applyBatch() {
  if (!batch.value?.count) return
  batch.value.apply()
  draft.value = ''
}

function focusMissing(index: number) {
  list.value?.children[index]?.querySelector('input')?.focus()
}
</script>

<template>
  <Modal :title="title" :busy="busy" class="mail-composer" @close="$emit('close')">
    <div class="row spread">
      <b>{{ contest.name }}</b>
      <span class="badge">{{ plan.recipients.length }} 位选手</span>
    </div>
    <div v-if="writing || action === 'remove'" class="list-note">
      <Info />
      <p v-if="writing"><template v-if="action === 'add' && selectedCount > plan.recipients.length">已跳过名单内的 {{ selectedCount - plan.recipients.length }} 人，原有内容保留。</template>保存名单不会发送邮件。请在「{{ mailKinds[plan.kind] }}」中核对后发送。</p>
      <p v-else>仅从本场{{ listName }}移出以下选手，保留报名资料和投递记录，其他名单和赛事不受影响。已发邮件无法撤回。</p>
    </div>
    <label v-if="writing && promotion" class="field">
      {{ detailLabel }}
      <input v-model="plan.nextEventName" autocomplete="off" placeholder="填写所选选手晋级的赛事名称" required :disabled="busy" />
      <small v-if="plan.nextEventName && !ready" class="error">{{ invalidMailDetail }}</small>
    </label>
    <div v-if="awards && action === 'add' && plan.recipients.length > 1" class="batch">
      <div class="row spread">
        <b>{{ byStudent ? '按学号粘贴' : '统一填写奖项' }}</b>
        <button v-if="batch" class="ghost" :disabled="busy" @click="draft = ''">清空输入</button>
        <button v-else class="ghost" :disabled="busy" @click="byStudent = !byStudent">{{ byStudent ? '统一填写奖项' : '按学号粘贴' }}</button>
      </div>
      <small v-if="byStudent" class="muted">从表格复制「学号」「奖项」两列。仅匹配下方选手，学号须保留前导零和大小写。</small>
      <div class="row">
        <textarea v-if="byStudent" v-model="draft" aria-label="粘贴学号和奖项" rows="3"
          placeholder="每行一人，学号和奖项用制表符分隔" :disabled="busy" />
        <input v-else v-model="draft" aria-label="统一填写奖项" autocomplete="off" placeholder="例如：一等奖" :disabled="busy" />
        <button :disabled="busy || !batch?.count" @click="applyBatch">
          {{ byStudent ? '应用到匹配选手' : '应用到全部' }}
        </button>
      </div>
      <div v-if="batch?.errors.length" class="issues error" role="alert">
        <div v-for="issue in batch.errors" :key="issue">{{ issue }}</div>
      </div>
      <small v-else-if="batch" class="muted">
        将填写 {{ batch.count }} 人<template v-if="batch.overwritten">，覆盖其中 {{ batch.overwritten }} 人已填的奖项</template>。请先应用或清空输入。
      </small>
      <small v-else class="muted">可在下方逐人填写或修改。</small>
    </div>
    <b v-else-if="awards && writing">奖项名称</b>
    <div v-if="awards && plan.recipients.length > 1" class="row" role="status">
      <b>奖项汇总</b>
      <div v-if="awards.counts.size" class="row counts">
        <span v-for="[award, count] in awards.counts" :key="award" class="badge">{{ award }} {{ count }} 人</span>
      </div>
      <button v-if="awards.first >= 0" class="ghost danger" :disabled="busy" @click="focusMissing(awards.first)">
        <span v-if="awards.missing">漏填 {{ awards.missing }} 人</span>
        <span v-if="awards.invalid">格式有误 {{ awards.invalid }} 人</span>
        定位
      </button>
    </div>
    <ul ref="list">
      <li v-for="person in plan.recipients" :key="person.id" v-memo="[person.detail, busy]">
        <div>
          <b>{{ person.name }}</b> <span class="muted">{{ person.studentId }}</span>
          <div class="muted">{{ person.email }}</div>
        </div>
        <div v-if="writing && !promotion">
          <input v-model="person.detail" :aria-label="'奖项 ' + person.name + ' ' + (person.studentId || person.email)"
            autocomplete="off" placeholder="填写奖项名称" :disabled="busy" required />
          <small v-if="person.detail && !validMailDetail(person.detail)" class="error">{{ invalidMailDetail }}</small>
        </div>
        <div v-else-if="!writing && plan.kind !== 'claim'" class="result">
          <small class="muted">{{ detailLabel }}</small>
          <b>{{ person.detail }}</b>
          <small v-if="person.sentDetail" class="muted">上次投递「{{ person.sentDetail }}」</small>
        </div>
      </li>
    </ul>
    <template v-if="action === 'resend'">
      <p class="error"><template v-if="plan.kind === 'claim'">补发使用原兑换码。</template>收件人可能重复收到邮件。</p>
      <label class="row">
        <input v-model="plan.reviewed" type="checkbox" :disabled="busy" />已核对收件人和内容，确认补发
      </label>
    </template>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <div class="row end">
      <button :disabled="busy" @click="$emit('close')">取消</button>
      <button :class="action === 'remove' ? 'danger' : 'primary'" :disabled="busy || !ready || unchanged" @click="$emit('confirm', plan)">
        {{ busy ? '提交中…' : buttons[action] }}
      </button>
    </div>
  </Modal>
</template>

<style scoped>
.mail-composer { width: min(calc(100% - 32px), 600px) }
.mail-composer[open]:has(.batch) { display: flex; flex-direction: column }
.mail-composer :deep(.stack) { min-height: 0 }
@media (max-width: 600px) {
  .mail-composer :deep(.stack) { gap: 12px }
}
.batch { display: grid; grid-template-columns: minmax(0, 1fr); gap: 6px }
.batch input { flex: 1 1 130px }
.batch textarea {
  flex: 1 1 240px; min-width: 0; resize: vertical; padding: 6px 11px; border-radius: 8px;
  border: 1px solid var(--border); font: inherit; color: inherit; background: var(--card);
}
.issues, .counts { max-height: 12dvh; overflow: auto }
.counts .badge { white-space: normal }
.result { display: grid; gap: 2px }
ul { list-style: none; padding: 0; margin: 0; overflow: auto; max-height: 40dvh; border: 1px solid var(--border); border-radius: 10px }
.batch ~ ul { min-height: 120px }
li { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 16px; padding: 10px 12px }
li + li { border-top: 1px solid var(--border) }
li > div { flex: 1 1 200px; min-width: 0 }
</style>
