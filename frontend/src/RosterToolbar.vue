<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { Award, Check, ChevronDown, ChevronLeft, ChevronRight, Copy, Download, Ellipsis, FileUp, KeyRound, ListFilter, Mail,
  Search, Trash2, Trophy, UserPlus, Users, X } from '@lucide/vue'
import { mailFilters, mailStatuses, type ListKind, type MailState } from './mail'
import { batchOperations, credentialState, credentialStates, detailLabel, emptyFilters, operations, rosterBatchLimit, statuses,
  type Filters, type Participant, type filterOptions } from './roster'

const props = defineProps<{
  chosen: Participant[]; options: ReturnType<typeof filterOptions>; busy: boolean
  total: number; matched: number; remaining?: number; mail?: MailState; picker?: boolean
}>()
defineEmits<{
  list: [kind: ListKind]; copy: []; importContest: []
  clear: []; enroll: [mode: 'single' | 'file']; credentials: []; unclaimed: []; operate: [mode: keyof typeof operations]
}>()
const filters = defineModel<Filters>({ required: true })
type Field = Exclude<keyof Filters, 'query'>
const selecting = computed(() => !props.picker && props.chosen.length > 0)
const names = computed(() => {
  const fields: Partial<Record<Field, string>> = {}
  if (!props.mail) fields.credentials = '账号密码'
  if (!detailLabel(props.mail)) fields.status = '兑换码状态'
  if (props.mail?.showDelivery) fields.mail = '投递状态'
  for (const { key, label } of props.options) fields[key] = label
  return fields
})
const labels = computed<Partial<Record<Field, Record<string, string>>>>(() => ({
  credentials: credentialStates, status: { unclaimed: '未领取', ...statuses },
  mail: props.mail?.kind === 'claim' ? mailFilters : mailStatuses,
}))
const active = computed(() => (Object.keys(names.value) as Field[]).filter(key => filters.value[key] !== ''))
const field = ref<Field>()
const search = ref('')
const choices = computed(() => {
  const key = field.value
  if (!key) return []
  const states = labels.value[key]
  if (states) return Object.keys(states)
  const option = props.options.find(item => item.key === key)!
  const needle = search.value.trim().toLowerCase()
  const values = option.missing ? [null, ...option.values] : option.values
  return needle ? values.filter(value => label(key, value).toLowerCase().includes(needle)) : values
})

function label(key: Field, value: string | null) {
  return value === null ? '未填（空值）' : labels.value[key]?.[value] ?? value
}

const allowed = computed(() => props.mail ? [] : batchOperations(props.chosen))
const primary = computed(() => allowed.value.filter(mode => mode === 'generate' || mode === 'issue' || mode === 'export'))
const secondary = computed(() => allowed.value.filter(mode => mode === 'reissue' || mode === 'revoke'))
const hint = computed(() => {
  if (props.chosen.length > rosterBatchLimit) return '批量操作每次最多 ' + rosterBatchLimit + ' 人'
  if (props.mail) return ''
  if (allowed.value.includes('generate') && !allowed.value.includes('issue')) {
    const ids = props.chosen.filter(row => !row.studentId).length
    const credentials = props.chosen.filter(row => credentialState(row) !== 'complete').length
    return [ids && ids + ' 人待补学号', credentials && credentials + ' 人待补齐账号密码'].filter(Boolean).join(' · ')
  }
  if (!primary.value.length && props.chosen.some(row => row.status !== props.chosen[0].status)) return '所选状态不同，仅显示共同可用的操作'
  return ''
})

const menu = ref<'filter' | 'actions' | 'list' | 'import'>()
const panel = ref<HTMLDivElement>()
function close(focus = true) {
  if (focus) (panel.value?.previousElementSibling as HTMLButtonElement)?.focus()
  menu.value = field.value = undefined
}
function outside(event: Event) {
  if (panel.value && !panel.value.parentElement!.contains(event.target as Node)) close(false)
}
onMounted(() => {
  document.addEventListener('pointerdown', outside)
  document.addEventListener('focusin', outside)
})
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', outside)
  document.removeEventListener('focusin', outside)
})
function openField(key?: Field) {
  field.value = key
  search.value = ''
  nextTick(() => panel.value?.querySelector<HTMLElement>('input, .choices button')?.focus())
}
function pick(key: Field, value: string | null) {
  filters.value = { ...filters.value, [key]: value }
  close()
}
function step(event: KeyboardEvent) {
  const items = [...panel.value!.querySelectorAll<HTMLElement>('button:enabled, input')]
  const current = items.indexOf(event.target as HTMLElement)
  items[(current + (event.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length].focus()
}
</script>

<template>
  <div class="roster-toolbar" @keydown.esc="close()">
    <div class="row bar" :class="{ selecting }">
      <template v-if="selecting">
        <button class="ghost selection" aria-label="清空选择" @click="$emit('clear')">
          <X /><b aria-live="polite">已选 {{ chosen.length }} 人</b>
        </button>
        <span v-if="hint" class="hint muted">{{ hint }}</span>
        <button v-for="mode in primary" :key="mode" :class="{ primary: mode === 'issue' || primary.length === 1 }"
          :disabled="busy" @click="$emit('operate', mode)">{{ operations[mode] }}</button>
        <button v-if="mail?.kind !== 'claim'" :disabled="busy || chosen.length > rosterBatchLimit" @click="$emit('copy')">
          <Copy />复制到其他比赛
        </button>
        <slot v-if="mail" name="selected" />
        <div v-else class="dropdown add-list">
          <button :aria-expanded="menu === 'list'" :disabled="busy || chosen.length > rosterBatchLimit"
            @click="menu === 'list' ? close() : menu = 'list'">加入名单<ChevronDown /></button>
          <div v-if="menu === 'list'" ref="panel" class="popup card" @keydown.up.down.prevent="step">
            <button @click="close(); $emit('list', 'promotion')"><Trophy />晋级名单<small>统一填写下一场赛事</small></button>
            <button @click="close(); $emit('list', 'award')"><Award />获奖名单<small>统一或逐人填写奖项</small></button>
          </div>
        </div>
      </template>
      <template v-else>
        <div class="search">
          <Search />
          <input v-model="filters.query" type="search" aria-label="搜索选手信息" :disabled="busy"
            placeholder="搜索名单" :title="'可搜索' + options.map(o => o.label).join('、')" autocomplete="off" />
        </div>
        <div class="dropdown filter">
          <button :disabled="busy" :aria-expanded="menu === 'filter'" @click="menu === 'filter' ? close() : menu = 'filter'">
            <ListFilter />筛选<span v-if="active.length" class="badge">{{ active.length }}</span>
          </button>
          <div v-if="menu === 'filter'" ref="panel" class="popup card" @keydown.up.down.prevent="step">
            <template v-if="field">
              <button class="back" @click="openField()"><ChevronLeft />{{ names[field] }}</button>
              <input v-if="!labels[field]" v-model="search" type="search" :aria-label="'查找' + names[field]" :placeholder="'查找' + names[field]" />
              <div class="choices">
                <button @click="pick(field, '')">全部{{ names[field] }}<Check v-if="filters[field] === ''" /></button>
                <button v-for="value in choices" :key="value ?? ''" :aria-pressed="filters[field] === value" @click="pick(field, value)">
                  <span>{{ label(field, value) }}</span><Check v-if="filters[field] === value" />
                </button>
              </div>
            </template>
            <div v-else class="choices">
              <button v-for="(name, key) in names" :key="key" @click="openField(key)">
                {{ name }}<small>{{ label(key, filters[key]) }}</small><ChevronRight />
              </button>
            </div>
          </div>
        </div>
      </template>
      <span v-if="picker" class="muted results" role="status">{{ matched === total ? '共 ' + total : '匹配 ' + matched + ' / ' + total }} 人</span>
      <slot v-else-if="mail && !selecting" />
      <div v-if="!mail && !picker" class="dropdown actions">
        <button :aria-expanded="menu === 'actions'" :disabled="busy || !total" @click="menu === 'actions' ? close() : menu = 'actions'">
          <template v-if="chosen.length"><Ellipsis />更多</template>
          <template v-else><Download />导出<ChevronDown /></template>
        </button>
        <div v-if="menu === 'actions'" ref="panel" class="popup card" @keydown.up.down.prevent="step">
          <button @click="close(); $emit('credentials')"><KeyRound />导出账号密码<small>{{ chosen.length ? '已选 / 全场' : '全场' }}</small></button>
          <button :disabled="!remaining" @click="close(); $emit('unclaimed')">
            <Mail />导出未领取邮箱<small>{{ active.length || filters.query.trim() ? '筛选内' : '全场' }} {{ remaining }} 人</small>
          </button>
          <hr v-if="secondary.length" />
          <button v-for="mode in secondary" :key="mode" @click="close(); $emit('operate', mode)">{{ mode === 'reissue' ? '更换兑换码' : '撤销兑换码' }}</button>
          <template v-if="allowed.includes('delete')">
            <hr />
            <button class="danger" @click="close(); $emit('operate', 'delete')"><Trash2 />删除选手</button>
          </template>
        </div>
      </div>
      <template v-if="!mail && !picker && !selecting">
        <button :disabled="busy" @click="$emit('enroll', 'single')"><UserPlus />添加选手</button>
        <div class="dropdown">
          <button class="primary" :disabled="busy" :aria-expanded="menu === 'import'"
            @click="menu === 'import' ? close() : menu = 'import'"><FileUp />批量导入<ChevronDown /></button>
          <div v-if="menu === 'import'" ref="panel" class="popup card" @keydown.up.down.prevent="step">
            <button @click="close(); $emit('enroll', 'file')"><FileUp />从文件导入<small>CSV / XLSX</small></button>
            <button @click="close(); $emit('importContest')"><Users />从其他比赛导入</button>
          </div>
        </div>
      </template>
    </div>
    <div v-if="!selecting && (active.length || filters.query.trim())" class="row applied">
      <button v-for="key in active" :key="key" :disabled="busy" :aria-label="'取消' + names[key] + '筛选'" @click="pick(key, '')">
        {{ names[key] }}<span :title="label(key, filters[key])">{{ label(key, filters[key]) }}</span><X />
      </button>
      <button class="ghost" :disabled="busy" @click="filters = emptyFilters()">清除筛选</button>
      <span v-if="!picker" class="muted" role="status">匹配 {{ matched }} 人</span>
    </div>
  </div>
</template>

<style scoped>
.roster-toolbar { font-size: 14px }
.bar { padding: 14px 16px }
.bar .search { max-width: 350px }
.bar:not(.selecting) .actions, .results { margin-left: auto }
.selecting { background: var(--muted); border-radius: 14px 14px 0 0 }
.selection { padding-inline: 5px; margin: 0 auto 0 0 }
.hint { font-size: 13px; margin-right: 8px }
.dropdown { position: relative }
.dropdown > button[aria-expanded=true] { border-color: var(--subtle) }
.popup {
  position: absolute; z-index: 2; top: calc(100% + 6px); right: 0; width: min(260px, calc(100vw - 68px));
  padding: 5px; border-radius: 11px; box-shadow: 0 6px 24px rgb(0 0 0 / .1); font-size: 13px;
}
.filter .popup { left: 0; right: auto }
.popup button {
  width: 100%; justify-content: flex-start; text-align: left; padding-inline: 9px;
  border-color: transparent; font-weight: 400;
}
.popup button span { white-space: normal; overflow-wrap: anywhere }
.popup button[aria-pressed=true] { background: var(--muted); font-weight: 600 }
.popup .back { font-weight: 600 }
.popup input { margin-block: 4px }
.popup small, .choices button svg { margin-left: auto; color: var(--subtle) }
.popup small + svg { margin-left: 0 }
.popup small, .applied button span { overflow: hidden; white-space: nowrap; text-overflow: ellipsis }
.popup small { font-size: 12px }
.popup hr { margin: 4px; border: none; border-top: 1px solid var(--border) }
.choices { max-height: min(320px, 45dvh); overflow-y: auto; overscroll-behavior: contain }
.applied { padding: 0 16px 12px; font-size: 13px }
.applied button { min-height: 29px; padding: 3px 7px; color: var(--subtle) }
.applied button span { max-width: 150px; color: var(--fg) }
.applied svg { width: 14px; height: 14px }
.applied > span { margin-left: auto }
@media (max-width: 700px) {
  .bar { padding: 12px; gap: 6px }
  .bar > button, .dropdown > button { font-size: 13px; padding-inline: 7px }
  .bar .search { max-width: none; min-width: 0; flex-basis: calc(100% - 116px) }
  .filter .popup { left: auto; right: 0 }
  .add-list .popup { max-width: calc(100vw - 120px) }
  .bar:not(.selecting) .actions { margin-left: 0; margin-right: auto }
  .bar:not(.selecting) .actions .popup { left: 0; right: auto }
  .hint { order: 1; width: 100% }
  .selecting { justify-content: flex-end }
  .applied { padding-inline: 12px }
}
@media (max-width: 380px) {
  .bar:not(.selecting) > button svg, .selecting .actions > button svg { display: none }
  .selecting { padding-inline: 8px; gap: 4px }
  .selecting > button, .selecting .actions > button { padding-inline: 4px }
  .selecting .selection { padding-inline: 0; gap: 3px }
}
</style>
