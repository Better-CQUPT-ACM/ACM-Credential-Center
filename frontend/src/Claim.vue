<script setup lang="ts">
import '@fontsource-variable/atkinson-hyperlegible-next'
import { computed, nextTick, ref, shallowRef } from 'vue'
import { Check, ChevronDown, CircleHelp, ClipboardPaste, Copy, Eye, EyeOff, IdCard, KeyRound, LoaderCircle, ShieldCheck } from '@lucide/vue'
import { claimCredentials, explain, type ContestPass } from './api'
import ThemeMenu from './ThemeMenu.vue'
import ClubBadge from './ClubBadge.vue'
import ChongqingStamp from './ChongqingStamp.vue'
import EnvelopePocket from './EnvelopePocket.vue'
import RiverCity from './RiverCity.vue'

const labels = { username: '比赛账号', password: '比赛密码', eventGroup: '赛事群' }
type CopyField = keyof typeof labels
const credentials = shallowRef<ContestPass>()
const showPassword = ref(true)
const studentId = ref('')
const code = ref('')
const showCode = ref(false)
const codeHasSpace = computed(() => /\s/u.test(code.value))
const busy = ref(false)
const error = ref('')
const copied = ref<CopyField | ''>('')
const saved = ref(false)
const input = ref<HTMLInputElement | HTMLTextAreaElement>()
const heading = ref<HTMLHeadingElement>()

async function toggleCode() {
  const field = input.value!
  const focused = document.activeElement === field
  const { selectionStart, selectionEnd } = field
  showCode.value = !showCode.value
  if (focused) {
    await nextTick()
    input.value?.focus({ preventScroll: true })
    input.value?.setSelectionRange(selectionStart, selectionEnd)
  }
}

function setCode(text: string) {
  // 实际粘贴的换行保留为空格供核对，显示时的自动折行不写入兑换码。
  code.value = text.replace(/\r\n?|\n/g, ' ')
  error.value = ''
}

async function paste() {
  const target = input.value
  if (!target || busy.value) return
  error.value = ''
  const before = code.value
  let text: string | undefined
  try {
    text = await navigator.clipboard?.readText?.()
  } catch (e) {
    if (!(e instanceof DOMException && ['NotAllowedError', 'SecurityError', 'NotFoundError'].includes(e.name))) throw e
  }
  if (busy.value || target !== input.value || before !== code.value) return
  if (text == null) error.value = '无法访问剪贴板，请手动粘贴兑换码。'
  else if (!text.trim()) error.value = '剪贴板里没有文字，请先复制邮件中的兑换码。'
  else setCode(text)
  target.focus()
}

async function claim() {
  if (busy.value || credentials.value) return
  busy.value = true
  error.value = ''
  try {
    credentials.value = await claimCredentials(studentId.value, code.value)
    studentId.value = code.value = ''
    showCode.value = false
    await nextTick()
    heading.value?.focus()
  } catch (e) {
    error.value = explain(e)
  } finally {
    busy.value = false
  }
}

async function copy(field: CopyField) {
  const current = credentials.value
  const value = current?.[field]
  if (!value) return
  error.value = ''
  copied.value = ''
  try {
    await navigator.clipboard.writeText(value)
    if (credentials.value === current) copied.value = field
  } catch {
    if (credentials.value !== current) return
    error.value = field === 'password' && !showPassword.value
      ? '无法复制，请点眼睛图标显示密码后手动复制。'
      : '无法复制，请选中文字手动复制。'
  }
}

function clear() {
  if (!saved.value) return
  credentials.value = undefined
  showPassword.value = true
  saved.value = false
  copied.value = error.value = ''
  nextTick(() => document.getElementById('student-id')?.focus())
}
</script>

<template>
  <main class="post-office">
    <RiverCity />
    <div class="letterhead">
      <div class="brand"><ClubBadge />CQUPT ACM</div>
      <ThemeMenu />
    </div>
    <section class="delivery" :class="{ opened: credentials }" aria-labelledby="claim-title">
      <svg class="flight" aria-hidden="true" viewBox="0 0 345 200" fill="none">
        <path d="M1 183C75 202 199 110 148 91C98 72 113 210 260 59" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-dasharray="5 8" />
        <g transform="translate(241 12) rotate(-7 44 36)" stroke="#236958" stroke-linejoin="round" stroke-width="1.5">
          <path d="M4 23L86 6 22 40Z" fill="#fcfaf0" />
          <path d="M22 40L86 6 29 49 17 64Z" fill="#8ab7a6" />
          <path d="M17 64L29 45 42 50Z" fill="#477f70" />
          <path d="M86 6L29 45 62 65Z" fill="#fffdf1" />
          <path d="M29 45L62 65 63 61Z" fill="#ddae59" stroke="none" />
        </g>
        <path fill="#c59742" d="M219 15q0 9 8 10-8 1-8 10-1-9-8-10 7-1 8-10m93 90q1 6 6 7-5 0-6 7 0-7-6-7 6-1 6-7"/>
      </svg>
      <svg class="balloon" viewBox="0 0 184 342" fill="none" aria-hidden="true">
        <defs>
          <radialGradient id="ac-gloss" cx=".33" cy=".24" r=".79">
            <stop stop-color="#62dbab" /><stop offset=".43" stop-color="#18ad76" />
            <stop offset=".79" stop-color="#067452" /><stop offset=".94" stop-color="#0b9262" /><stop offset="1" stop-color="#43b889" />
          </radialGradient>
        </defs>
        <path d="M87 148c-25 56 57 66 1 105-21 14-39 8-42-4s15-16 16-4c2 15-19 35-57 55" stroke="#55957b" stroke-width="1.4" />
        <g transform="rotate(13 97 92)">
          <path d="M101 147l-6 12q7 3 13-1l-4-11" fill="#047f51"/>
          <path d="M103 151c-16 1-60-32-62-77C39 38 63 13 97 12c33-2 59 22 61 56 3 42-36 82-55 83" fill="url(#ac-gloss)" />
          <path d="M56 63c1-14 11-31 24-33 8-1 3 7-4 13S62 62 60 66s-5 1-4-3" fill="#fff" opacity=".64" />
          <path d="M143 42q10 15 7 33" stroke="#d6ffcb" opacity=".56" stroke-width="2.5" stroke-linecap="round" />
          <text x="101" y="96" text-anchor="middle" fill="#f8fff0" font-family="Arial,sans-serif" font-weight="900" font-size="38" font-style="italic">{{ credentials ? 'AC' : '0' }}</text>
          <path d="M98 151h9" stroke="#ddae59" stroke-width="4" stroke-linecap="round"/>
        </g>
        <path fill="#cea154" d="M24 102q0 12 9 13-9 1-9 13-1-12-10-13 9-1 10-13m132 37q0 9 8 10-8 0-8 10-1-9-8-10 7-1 8-10"/>
      </svg>
      <div class="envelope">
        <article class="paper">
          <header class="paper-heading">
            <div class="kicker" lang="en">{{ credentials ? 'CQUPT ACM' : 'PROBLEM 0' }}</div>
            <h1 id="claim-title" ref="heading" tabindex="-1">
              <span v-if="credentials" class="sr-only">领取成功，</span>
              {{ credentials ? credentials.eventName || '参赛凭证' : '领取比赛账号' }}
            </h1>
            <p v-if="!credentials" class="wish">愿你一发 <b>AC</b>，满载而归！</p>
            <ChongqingStamp v-if="!credentials" class="stamp" />
            <div v-else class="accepted" lang="en"><b>AC</b>Accepted</div>
          </header>
          <form v-if="!credentials" id="claim-form" class="letter-body" autocomplete="off" method="post" @submit.prevent="claim">
            <label class="field">学号
              <span class="control">
                <IdCard aria-hidden="true" />
                <input id="student-id" v-model="studentId" type="text" required autocomplete="off"
                  :disabled="busy" placeholder="输入报名学号" autocapitalize="none" :spellcheck="false" @input="error = ''" />
              </span>
            </label>
            <div class="field">
              <label for="code">兑换码</label>
              <div class="control code-control">
                <KeyRound aria-hidden="true" />
                <span v-if="showCode" class="code-size" aria-hidden="true">{{ code }}</span>
                <component :is="showCode ? 'textarea' : 'input'" id="code" ref="input" :value="code" required
                  v-bind="showCode ? { rows: 1 } : { type: 'password' }"
                  :disabled="busy" placeholder="输入邮件兑换码" autocomplete="off"
                  :aria-describedby="codeHasSpace ? 'code-space' : undefined"
                  :spellcheck="false" autocapitalize="none" autocorrect="off" enterkeyhint="go"
                  @input="setCode(($event.target as HTMLInputElement).value)"
                  @keydown.enter.prevent="!$event.isComposing && input?.form?.requestSubmit()" />
                <div class="code-actions">
                  <button type="button" class="ghost" :disabled="busy" :aria-label="showCode ? '隐藏兑换码' : '显示兑换码'"
                    @mousedown.prevent @click="toggleCode">
                    <EyeOff v-if="showCode" /><Eye v-else />
                  </button>
                  <button type="button" class="ghost" :disabled="busy" aria-label="粘贴兑换码" @click="paste">
                    <ClipboardPaste /><span>粘贴</span>
                  </button>
                </div>
              </div>
              <small v-if="codeHasSpace" id="code-space" role="status">兑换码包含空格，请核对。</small>
            </div>
            <p v-if="error" class="error" role="alert">{{ error }}</p>
          </form>
          <div v-else class="result">
            <p class="salutation"><template v-if="credentials.name">{{ credentials.name }}同学，</template>见信好！</p>
            <div class="pass">
              <template v-for="(label, field) in labels" :key="field">
                <div v-if="credentials[field]" class="pass-row">
                  <div class="pass-field">
                    <span class="pass-label">{{ label }}</span>
                    <code v-if="field !== 'password' || showPassword" :class="field" dir="ltr">{{ credentials[field] }}</code>
                    <span v-else class="masked" aria-label="密码已隐藏">••••••••</span>
                  </div>
                  <div class="actions">
                    <button v-if="field === 'password'" type="button" class="ghost"
                      :aria-label="showPassword ? '隐藏密码' : '显示密码'" @click="showPassword = !showPassword; error = ''">
                      <EyeOff v-if="showPassword" /><Eye v-else />
                    </button>
                    <button type="button" class="ghost copy" :aria-label="'复制' + label" @click="copy(field)">
                      <Check v-if="copied === field" /><Copy v-else />
                      <span>{{ copied === field ? '已复制' : '复制' }}</span>
                    </button>
                  </div>
                </div>
              </template>
              <div v-if="credentials.room" class="pass-row">
                <span class="pass-label">考场号</span><b>{{ credentials.room }}</b>
              </div>
              <div class="char-guide" role="group" aria-label="易混淆字符对照">
                <span>小写<b>o</b></span>
                <span>大写<b>O</b></span>
                <span>数字<b>0</b></span>
              </div>
            </div>
            <span class="sr-only" role="status">{{ copied ? '已复制' + labels[copied] : '' }}</span>
            <p v-if="error" class="error" role="alert">{{ error }}</p>
            <p class="safety"><ShieldCheck />{{ copied === 'password' ? '已复制密码，用完请清空剪贴板。' : '离开后无法再次查看，请及时保存。' }}</p>
            <footer class="signature">
              <p class="wish">愿你一发 <b>AC</b>，满载而归！</p>
              <p>重邮 ACM 协会</p>
            </footer>
          </div>
          <p v-if="!credentials" class="safety"><ShieldCheck />兑换码仅限使用一次，请勿转发。</p>
        </article>
        <svg v-if="credentials" class="circuit" viewBox="0 0 300 80" stroke="currentColor" stroke-width="1.35"
          stroke-linecap="round" stroke-linejoin="round" fill="none" aria-hidden="true">
          <g id="pass-traces">
            <path d="M3 21h37l15 15h26l15 15h34M31 59h41l14-14h5M73 20h15l15 15h27M109 21l6 6h15m-21 16h21M85 74l15-15h30" />
            <circle cx="70" cy="20" r="3"/><circle cx="107" cy="19" r="3"/><circle cx="106" cy="43" r="3"/>
            <circle cx="82" cy="76" r="3"/><circle cx="28" cy="59" r="3"/>
            <path d="M138 20v-7m8 7V8m-8 56v7m8-7v10" />
          </g>
          <use href="#pass-traces" transform="translate(300 0) scale(-1 1)" />
          <rect x="130" y="20" width="40" height="44" rx="4"/>
          <path d="M140 36l7 6-7 6m10 0h10" stroke-width="2.5" />
        </svg>
        <EnvelopePocket :opened="!!credentials" />
        <button v-if="!credentials" class="seal-target" type="submit" form="claim-form"
          aria-labelledby="seal-hint" :disabled="busy">
          <span id="seal-hint" aria-live="polite">
            {{ busy ? 'Judging…' : '点击印章拆信' }}
            <LoaderCircle v-if="busy" class="judging" aria-hidden="true" />
            <ChevronDown v-else aria-hidden="true" />
          </span>
        </button>
      </div>
      <div class="afterword">
        <details v-if="!credentials">
          <summary><CircleHelp />没收到兑换码？<ChevronDown /></summary>
          <p>请检查垃圾邮件，或联系组委会补发。</p>
        </details>
        <div v-else class="save-check">
          <label><input v-model="saved" type="checkbox" />我已保存账号和密码</label>
          <button class="primary" :disabled="!saved" @click="clear">清除信息</button>
        </div>
      </div>
    </section>
  </main>
</template>

<style scoped src="./claim.css"></style>
