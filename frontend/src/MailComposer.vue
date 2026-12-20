<script setup lang="ts">
import { computed, ref } from 'vue'
import { Info } from '@lucide/vue'
import { mailKinds, validMailDetail, type MailPlan } from './mail'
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
const invalidText = '请填写 1 至 128 个字符，不含控制或隐藏字符。'
const list = ref<HTMLUListElement>()
const initialDetail = plan.value.recipients[0].detail
const unchanged = computed(() => action.value === 'edit' &&
  (promotion.value ? plan.value.nextEventName : plan.value.recipients[0].detail).trim() === initialDetail)
const missing = computed(() => writing.value && plan.value.kind === 'award'
  ? plan.value.recipients.findIndex(r => !validMailDetail(r.detail)) : -1)
const ready = computed(() => {
  if (writing.value) return promotion.value ? validMailDetail(plan.value.nextEventName) : missing.value < 0
  return action.value !== 'resend' || plan.value.reviewed
})

function focusMissing() {
  list.value?.children[missing.value]?.querySelector('input')?.focus()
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
      <p v-else>将从{{ listName }}中移出以下选手，并清除对应的{{ detailLabel }}。本场报名资料会保留。</p>
    </div>
    <label v-if="writing && promotion" class="field">
      {{ detailLabel }}
      <input v-model="plan.nextEventName" autocomplete="off" placeholder="填写所选选手晋级的赛事名称" required :disabled="busy" />
      <small v-if="plan.nextEventName && !ready" class="error">{{ invalidText }}</small>
    </label>
    <div v-if="writing && !promotion" class="row spread">
      <b>{{ action === 'edit' ? '奖项名称' : '逐人填写奖项' }}</b>
      <span v-if="missing < 0 && plan.recipients.length > 1" class="muted">已全部填写</span>
      <button v-else-if="plan.recipients.length > 3" class="ghost" :disabled="busy" @click="focusMissing">转到待填奖项（第 {{ missing + 1 }} 人）</button>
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
          <small v-if="person.detail && !validMailDetail(person.detail)" class="error">{{ invalidText }}</small>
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
.list-note { display: flex; gap: 8px; align-items: start; padding: 10px 12px; border-radius: 8px; background: var(--muted) }
.list-note svg { margin-top: 3px }
.result { display: grid; gap: 2px }
ul { list-style: none; padding: 0; margin: 0; overflow: auto; max-height: 40dvh; border: 1px solid var(--border); border-radius: 10px }
li { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 16px; padding: 10px 12px }
li + li { border-top: 1px solid var(--border) }
li > div { flex: 1 1 200px; min-width: 0 }
</style>
