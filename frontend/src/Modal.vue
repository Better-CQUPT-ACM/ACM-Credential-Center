<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { X } from '@lucide/vue'

defineProps<{ title: string; busy: boolean }>()
defineEmits<{ close: [] }>()
const panel = ref<HTMLDialogElement>()
onMounted(() => panel.value?.showModal())
onBeforeUnmount(() => panel.value?.close())
</script>

<template>
  <dialog ref="panel" class="card" aria-labelledby="dialog-title" @cancel.prevent="!busy && $emit('close')">
    <div class="stack">
      <div class="row spread">
        <h2 id="dialog-title">{{ title }}</h2>
        <button type="button" class="icon-btn ghost" :disabled="busy" aria-label="关闭" @click="$emit('close')"><X /></button>
      </div>
      <slot />
    </div>
  </dialog>
</template>
