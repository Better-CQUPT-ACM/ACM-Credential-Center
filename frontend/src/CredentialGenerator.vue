<script setup lang="ts">
import { computed, nextTick, reactive, ref, shallowRef } from 'vue'
import { GripHorizontal, Plus, RefreshCw, X } from '@lucide/vue'
import { type AdminApi, RequestError, TransferError, validStudentId } from './api'
import { blockTypes, example, generationPlan, generatorDraft, lengths, moveBlock, patternError, patternExample, separators, type BlockType } from './generator'
import type { Contest, Participant } from './roster'
import Modal from './Modal.vue'

const props = defineProps<{ people: Participant[]; contest: Contest; api: AdminApi }>()
const emit = defineEmits<{ close: []; complete: [message: string] }>()
const busy = ref(false)
const reviewing = ref(false)
const uncertain = ref(false)
const error = ref('')
const draft = reactive(generatorDraft())
const { account, password } = draft
const fields = {
  account: { name: '账号', modes: [{ random: false, label: '按学号生成' }, { random: true, label: '全随机' }] },
  password: { name: '密码', modes: [{ random: true, label: '随机强密码' }, { random: false, label: '易记组合' }] },
}
const grid = ref<HTMLDivElement | null>(null)
const picker = ref<number>()
const initial: BlockType[] = ['word', 'symbol', 'digits', 'cap']
const blocks = ref(initial.map((type, id) => ({ type, id })))
let nextId = blocks.value.length
const plan = computed(() => generationPlan(props.people, draft, blocks.value.map(b => b.type)))
const resetting = computed(() => plan.value.resetAccounts > 0 || plan.value.resetPasswords > 0)

const roll = ref(0)
const examples = [
  { account: 'q8tk2mr7dx3kp7a2sf6n', password: 'Q7v#H3mTr8!wxE4sKp9&' },
  { account: '7myq2nsk8a6pj2y93zvw', password: 'Yw6@kMN5$bv3Qx9Wen7!' },
  { account: 'b2g4mjra63nks27cfx6d', password: 'Zy4!W9fks8Q%p7Bt6aEm' },
]
const sample = computed(() => examples[roll.value % examples.length])
const accountSample = computed(() => account.random ? sample.value.account.slice(0, account.length) : '002710' + plan.value.suffix)

function choose(index: number) {
  picker.value = index === picker.value ? undefined : index
}

function edit(index: number, type?: BlockType) {
  if (!type) blocks.value.splice(index, 1)
  else if (index === blocks.value.length) blocks.value.push({ type, id: nextId++ })
  else blocks.value[index].type = type
  picker.value = undefined
  nextTick(() => grid.value?.querySelectorAll<HTMLButtonElement>('.face, .add')[index].focus())
}

function move(index: number, offset: number) {
  const to = index + offset
  if (!blocks.value[to]) return
  picker.value = undefined
  blocks.value = moveBlock(blocks.value, index, to)
}

// 拖动期间只改变视觉位置，松手后再提交顺序，避免移动 DOM 打断触屏捕获。
const motion = shallowRef<{ from: number; to: number; x: number; y: number; slots: DOMRect[] }>()
const arranged = computed(() => motion.value ? moveBlock(blocks.value, motion.value.from, motion.value.to) : blocks.value)
const combo = computed(() => patternExample(arranged.value, password.separator, roll.value))
let dragged = false

function position(i: number) {
  if (!motion.value) return
  const { from, x, y, slots } = motion.value
  const slot = slots[arranged.value.indexOf(blocks.value[i])]
  const dx = i === from ? x : slot.left - slots[i].left
  const dy = i === from ? y : slot.top - slots[i].top
  return { transform: 'translate(' + dx + 'px,' + dy + 'px)' }
}

function startDrag(e: PointerEvent, from: number) {
  if (!e.isPrimary || e.button !== 0) return
  dragged = false
  if (blocks.value.length < 2) return
  const face = e.currentTarget as HTMLButtonElement
  const slots = Array.from(grid.value!.querySelectorAll('.piece'), node => node.getBoundingClientRect())
  face.setPointerCapture(e.pointerId)
  face.onpointermove = event => {
    const x = event.clientX - e.clientX, y = event.clientY - e.clientY
    if (!dragged && Math.hypot(x, y) < 6) return
    dragged = true
    const distance = slots.map(r => Math.hypot(r.left - slots[from].left - x, r.top - slots[from].top - y))
    motion.value = { from, to: distance.indexOf(Math.min(...distance)), x, y, slots }
  }
  face.onpointerup = face.onlostpointercapture = event => {
    face.onpointerup = face.onlostpointercapture = face.onpointermove = null
    if (motion.value && event.type === 'pointerup') move(from, motion.value.to - from)
    motion.value = undefined
  }
}

const validation = computed(() => {
  const { count, body, suffix } = plan.value
  if (!count) return '当前规则下没有需要生成的项目。'
  if (body.account?.mode === 'student' && suffix && !validStudentId(suffix)) {
    return '统一后缀最多 64 个字符，不能包含空白或隐藏字符。'
  }
  return body.password?.mode === 'pattern' ? patternError(combo.value) : ''
})

async function submit() {
  if (busy.value || validation.value) return
  error.value = ''
  if (resetting.value && !reviewing.value) {
    reviewing.value = true
    return
  }
  busy.value = true
  let result: { count: number }
  try {
    result = await props.api('/events/' + props.contest.id + '/credentials/generate', plan.value.body)
  } catch (e) {
    if (e instanceof RequestError) error.value = e.message
    else if (e instanceof TransferError) uncertain.value = true
    else throw e
    return
  } finally {
    busy.value = false
  }
  if (!Number.isInteger(result?.count) || result.count < 1 || result.count > props.people.length) uncertain.value = true
  else emit('complete', '已为 ' + result.count + ' 位选手生成账号或密码。')
}
</script>

<template>
  <Modal class="generator" :busy="busy" :title="reviewing ? '确认重设' : '生成账号密码'" @close="$emit('close')">
    <p class="muted">{{ contest.name }} · {{ people.length === 1 ? people[0].name + ' ' + people[0].studentId : '已选 ' + people.length + ' 人' }}</p>
    <p v-if="uncertain" class="error" role="alert">无法确认生成结果，请关闭窗口并刷新名单核对。</p>
    <template v-else>
      <template v-if="reviewing">
        <p>将为 {{ plan.count }} 人生成凭据，其中会覆盖 {{ plan.resetAccounts }} 个已有账号、{{ plan.resetPasswords }} 个已有密码。</p>
        <p class="error">此前导出的资料可能失效。比赛平台上的账号密码不会同步更新。</p>
      </template>
      <template v-else>
        <fieldset v-for="(field, key) in draft" :key="key" :disabled="busy" class="settings">
          <div class="row spread">
            <label class="row"><input v-model="field.enabled" type="checkbox" @change="field.overwrite = false" /><b>生成{{ fields[key].name }}</b></label>
            <div v-if="field.enabled" class="modes" role="group" :aria-label="fields[key].name + '规则'">
              <button v-for="mode in fields[key].modes" :key="mode.label" :aria-pressed="field.random === mode.random"
                @click="field.random = mode.random; picker = undefined">{{ mode.label }}</button>
            </div>
          </div>
          <template v-if="field.enabled">
            <div v-if="field.random" class="row spread">
              <label class="row">{{ fields[key].name }}长度
                <select v-model="field.length"><option v-for="n in lengths" :key="n" :value="n">{{ n }}</option></select> 位
              </label>
              <span class="muted">{{ key === 'account' ? '小写字母和数字' : '大写、小写、数字和符号' }}</span>
            </div>
            <div v-else-if="key === 'account'" class="row spread">
              <label class="row">统一后缀<input v-model="account.suffix" type="text" autocomplete="off" placeholder="例如 _acm" :spellcheck="false" /></label>
              <span class="muted">留空时直接使用原学号</span>
            </div>
            <template v-else>
              <div class="row spread muted">
                <span>拖动排序，点按更换类型</span>
                <span aria-live="polite">{{ blocks.length }} 个方块 · 共 {{ combo.length }} 位</span>
              </div>
              <div :ref="node => grid = node as HTMLDivElement | null" class="blocks" :class="{ dragging: motion }" role="group" aria-label="密码方块">
                <div v-for="(block, i) in blocks" :key="block.id" class="piece" :data-type="block.type"
                  :class="{ moving: motion?.from === i }" :style="position(i)">
                  <button class="face" :aria-expanded="picker === i" :aria-label="'第 ' + (i + 1) + ' 块，' + blockTypes[block.type] + '，左右键移动'"
                    @pointerdown="startDrag($event, i)" @touchmove.prevent @click="(!$event.detail || !dragged) && choose(i)"
                    @keydown.left.prevent="move(i, -1)" @keydown.right.prevent="move(i, 1)" @keydown.delete.prevent="edit(i)">
                    <GripHorizontal /><code>{{ example(block.type, block.id + roll) }}</code>{{ blockTypes[block.type] }}
                  </button>
                  <button class="cut" :aria-label="'删除第 ' + (i + 1) + ' 块'" @click="edit(i)"><X /></button>
                </div>
                <button v-if="blocks.length < 20" class="add" :aria-expanded="picker === blocks.length" @click="choose(blocks.length)">
                  <Plus />新建方块
                </button>
              </div>
              <div v-if="picker !== undefined" class="panel">
                <div class="row spread">
                  <b>{{ picker === blocks.length ? '新建方块' : '更换第 ' + (picker + 1) + ' 块' }}</b>
                  <button class="ghost" @click="picker = undefined">取消</button>
                </div>
                <div class="row">
                  <button v-for="(label, type) in blockTypes" :key="type" :data-type="type"
                    :aria-pressed="blocks[picker]?.type === type" @click="edit(picker, type)">{{ label }}</button>
                </div>
              </div>
              <div class="row spread">
                <label class="row">分隔符<select v-model="password.separator">
                  <option value="">无</option>
                  <option value="random">随机</option>
                  <option v-for="s in separators" :key="s" :value="s">{{ s }}</option>
                </select></label>
                <code v-if="motion">{{ combo }}</code>
              </div>
            </template>
            <label v-if="plan.existing[key]" class="row">
              <input v-model="field.overwrite" type="checkbox" />同时重设已有{{ fields[key].name }}（{{ plan.existing[key] }} 人）
            </label>
          </template>
        </fieldset>
        <div v-if="account.enabled || password.enabled" class="panel">
          <div class="row spread">
            <b>格式示例</b>
            <button v-if="password.enabled || account.random" class="ghost" :disabled="busy" @click="roll++"><RefreshCw />换一组</button>
          </div>
          <div v-if="account.enabled" class="row"><span class="muted">账号</span><code>{{ accountSample }}</code></div>
          <div v-if="password.enabled" class="row"><span class="muted">密码</span><code>{{ password.random ? sample.password.slice(0, password.length) : combo || '未添加方块' }}</code></div>
        </div>
      </template>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div class="row end">
        <p v-if="!reviewing" role="status" class="effect" :class="{ muted: validation }">
          {{ validation || (resetting ? '含重设项' : '只补空项') + ' · 生成后 ' + plan.ready + '/' + people.length + ' 人账号密码齐全' }}
        </p>
        <button v-if="reviewing" :disabled="busy" @click="reviewing = false; error = ''">返回修改</button>
        <button v-else :disabled="busy" @click="$emit('close')">取消</button>
        <button class="primary" :disabled="busy || !!validation" @click="submit">
          {{ busy ? '生成中…' : reviewing ? '确认重设' : resetting ? '核对变更' : '确认生成（' + plan.count + ' 人）' }}
        </button>
      </div>
    </template>
  </Modal>
</template>

<style scoped>
.generator { width: min(calc(100% - 32px), 650px) }
.effect { margin-right: auto }
.settings, .panel { display: grid; min-width: 0; gap: 12px }
.settings { border: none; border-top: 1px solid var(--border); padding: 14px 0 0; margin: 0 }
.settings input[type=text] { width: 150px }
.muted, .panel button { font-size: 13px }
.panel { padding: 8px 14px 12px; background: var(--muted); border-radius: 10px; gap: 6px }
.panel .ghost { color: var(--subtle); padding: 2px 4px; min-height: 28px }
.panel code { font-size: 15px }
.modes { display: flex; padding: 3px; border-radius: 9px; background: var(--muted) }
.modes button { padding: 4px 10px; min-height: 32px; border-color: transparent; background: transparent; color: var(--subtle) }
.modes button[aria-pressed=true] {
  color: var(--fg); background: var(--card); border-color: var(--border); box-shadow: 0 1px 3px rgb(0 0 0 / .08);
}
.blocks { display: grid; grid-template-columns: repeat(auto-fill, minmax(104px, 1fr)); gap: 10px }
.piece { position: relative; user-select: none }
.dragging .piece:not(.moving) { transition: transform .15s ease }
.piece.moving { z-index: 1 }
[data-type=word] { --tone: light-dark(#146346, #9fe3c5) }
[data-type=digits], [data-type=two] { --tone: light-dark(#2759ac, #b4d1ff) }
[data-type=upper], [data-type=lower], [data-type=cap] { --tone: light-dark(#6d43ad, #d9c1ff) }
[data-type=symbol] { --tone: light-dark(#94510c, #ffca87) }
.face, .panel [data-type] {
  background: color-mix(in srgb, var(--tone) 9%, var(--card));
  color: var(--tone); border-color: color-mix(in srgb, var(--tone) 22%, var(--card));
}
.face, .add { width: 100%; min-height: 104px; flex-direction: column; gap: 4px; border-radius: 12px; font-size: 13px }
.face { padding: 20px 0 0; touch-action: none; cursor: grab; -webkit-touch-callout: none }
.face code { font-size: 21px; font-weight: 600 }
.face svg { position: absolute; top: 9px; left: 10px; opacity: .65 }
.moving .face { cursor: grabbing; box-shadow: 0 6px 16px rgb(0 0 0 / .15), inset 0 0 0 1.5px currentColor }
.cut { position: absolute; top: 0; right: 0; width: 34px; min-height: 34px; padding: 0; border: none; color: var(--tone); background: transparent }
.add { color: var(--subtle); border: 1.5px dashed var(--subtle) }
.add svg { width: 24px; height: 24px }
.blocks button[aria-expanded=true], .panel button[aria-pressed=true] { box-shadow: inset 0 0 0 1.5px currentColor }
.face:hover:enabled, .panel [data-type]:hover:enabled { background: color-mix(in srgb, var(--tone) 14%, var(--card)) }
@media (max-height: 820px) {
  .generator :deep(.stack) { gap: 12px }
  .settings { gap: 9px; padding-top: 10px }
}
@media (max-width: 580px) {
  .blocks { grid-template-columns: repeat(auto-fill, minmax(89px, 1fr)); gap: 8px }
  .modes button { font-size: 13px; padding-inline: 6px }
}
@media (pointer: coarse) {
  .cut { width: 44px; min-height: 44px; padding: 0 0 10px 10px }
  .modes button, .panel button { min-height: 44px }
}
</style>
