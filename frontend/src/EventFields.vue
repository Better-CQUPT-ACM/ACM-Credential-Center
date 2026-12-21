<script setup lang="ts">
import type { ContestDetails } from './roster'

defineProps<{ busy: boolean; clearable?: boolean }>()
const draft = defineModel<Required<ContestDetails>>({ required: true })
</script>

<template>
  <label class="field">赛事名称<input v-model.trim="draft.name" required maxlength="100" :disabled="busy" /></label>
  <div class="field">
    <label for="event-group">赛事群（选填）</label>
    <div class="row">
      <input id="event-group" v-model.trim="draft.eventGroup" placeholder="群号或入群链接，领取成功后显示" maxlength="256" :disabled="busy" />
      <button v-if="clearable" type="button" :disabled="busy || !draft.eventGroup" @click="draft.eventGroup = ''">清空</button>
    </div>
  </div>
  <label class="field">开始领取<input v-model="draft.startsAt" type="datetime-local" step="any" required :disabled="busy" /></label>
  <label class="field">截止领取<input v-model="draft.endsAt" type="datetime-local" step="any" required :disabled="busy" /></label>
</template>

<style scoped>
#event-group { flex: 1 }
</style>
