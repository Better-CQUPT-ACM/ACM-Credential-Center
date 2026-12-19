<script setup lang="ts">
import { ref, watch } from 'vue'
import { Check, Moon, Sun } from '@lucide/vue'

const choices = { system: '跟随系统', light: '浅色模式', dark: '深色模式' } as const
const active = ref<keyof typeof choices>('system')
const menu = ref<HTMLDetailsElement>()
try {
  const saved = localStorage.getItem('acm.theme')
  if (saved === 'dark' || saved === 'light') active.value = saved
} catch { /* 浏览器可能禁用站点存储。 */ }

watch(active, theme => {
  document.documentElement.dataset.theme = theme
  try { localStorage.setItem('acm.theme', theme) } catch { /* 仍可在本页切换。 */ }
}, { immediate: true })

function close() {
  if (menu.value) menu.value.open = false
}
</script>

<template>
  <details ref="menu" class="theme" @keydown.esc="close" @focusout="e => {
    if (!menu?.contains(e.relatedTarget as Node | null)) close()
  }">
    <summary class="btn icon-btn" aria-label="切换主题" title="切换主题">
      <Sun class="sun" /><Moon class="moon" />
    </summary>
    <div class="theme-options card">
      <button v-for="(label, value) in choices" :key="value" type="button"
        :aria-pressed="active === value" @click="active = value; close()">
        <Check v-if="active === value" /><span v-else />{{ label }}
      </button>
    </div>
  </details>
</template>
