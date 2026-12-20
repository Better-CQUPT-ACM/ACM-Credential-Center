<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Award, KeyRound, Trophy } from '@lucide/vue'
import { explain, type AdminApi } from './api'
import { mailKinds, type MailKind } from './mail'

type IDs = Record<MailKind, string>
type Settings = IDs & { version: number; serviceReady: boolean }
const props = defineProps<{ api: AdminApi }>()
const kinds = Object.keys(mailKinds) as MailKind[]
const icons = { claim: KeyRound, promotion: Trophy, award: Award }
const saved = ref<Settings>()
const ids = ref<IDs>({ claim: '', promotion: '', award: '' })
const busy = ref(false)
const error = ref('')
const notice = ref('')
const changed = computed(() => kinds.some(kind => ids.value[kind] !== saved.value?.[kind]))

function invalid(value: string) {
  return !!value && (!/^[0-9]{1,20}$/.test(value) || BigInt(value) === 0n || BigInt(value) > 18446744073709551615n)
}

async function update(save = false) {
  if (busy.value) return
  busy.value = true
  error.value = notice.value = ''
  try {
    const body = save ? { version: saved.value!.version, ...ids.value } : undefined
    const data = await props.api<Settings>('/mail/templates', body)
    saved.value = data
    for (const kind of kinds) ids.value[kind] = data[kind]
    if (save) notice.value = '模板 ID 已保存。'
  } catch (e) {
    error.value = explain(e)
  } finally {
    busy.value = false
  }
}
onMounted(() => update())
</script>

<template>
  <section class="card stack templates">
    <div>
      <h1>模板管理</h1>
      <p class="muted">所有赛事共用。填写腾讯云 SES 审核通过的模板 ID，保存后生效。留空会暂停该类邮件，名单仍可编辑。</p>
    </div>
    <p v-if="error" class="error" role="alert">{{ error }} <button :disabled="busy" @click="update()">重新加载</button></p>
    <p v-if="!saved && busy" class="muted">正在读取模板…</p>
    <form v-if="saved" @submit.prevent="update(true)" @input="notice = ''">
      <p v-if="!saved.serviceReady" class="setup">服务器尚未配置有效的 SES 发信凭据和发信地址。可以先保存模板 ID。</p>
      <div v-for="kind in kinds" :key="kind" class="template">
        <div class="row">
          <component :is="icons[kind]" /><h2>{{ mailKinds[kind] }}</h2>
          <span v-if="ids[kind] !== saved[kind]" class="badge">待保存</span>
          <span v-else class="badge" :class="{ delivered: saved[kind] && saved.serviceReady }">
            {{ !saved[kind] ? '未配置' : saved.serviceReady ? '已配置' : '已保存' }}
          </span>
        </div>
        <label class="field">
          <input v-model.trim="ids[kind]" :aria-label="mailKinds[kind] + '模板 ID'" inputmode="numeric" autocomplete="off"
            placeholder="填写模板 ID" :disabled="busy" :aria-invalid="invalid(ids[kind])" />
          <small v-if="invalid(ids[kind])" class="error">请填写有效的正整数 ID 或留空。</small>
        </label>
      </div>
      <div class="row end">
        <span v-if="notice" role="status">{{ notice }}</span>
        <button class="primary" :disabled="busy || !changed || kinds.some(kind => invalid(ids[kind]))">
          {{ busy ? '处理中…' : '保存模板' }}
        </button>
      </div>
    </form>
  </section>
</template>

<style scoped>
.templates { padding: clamp(18px, 3vw, 32px) }
.setup { padding: 12px 14px; background: var(--muted); border-radius: 8px; margin-bottom: 16px }
.template { display: grid; grid-template-columns: 1fr minmax(220px, 45%); gap: 12px; padding: 20px 0; align-items: center; border-top: 1px solid var(--border) }
.template input { font-variant-numeric: tabular-nums }
.template input[aria-invalid=true] { border-color: var(--danger) }
.end { border-top: 1px solid var(--border); padding-top: 20px }
@media (max-width: 680px) {
  .template { grid-template-columns: 1fr; padding-block: 18px }
}
</style>
