<script setup lang="ts">
import { useId } from 'vue'
import logo from './club.png'

defineProps<{ gold?: boolean }>()
const id = useId()
</script>

<template>
  <svg viewBox="187 0 940 940" aria-hidden="true" focusable="false">
    <defs>
      <clipPath :id="id + '-badge'">
        <path d="M645 11C780 33 908 134 987 246Q1030 233 1059 267Q1090 273 1089 327L1096 390Q1122 451 1102 474C1124 741 920 852 650 935C352 853 195 718 202 500C208 273 430 43 645 11Z" />
      </clipPath>
      <filter v-if="gold" :id="id + '-emboss'" color-interpolation-filters="sRGB">
        <feColorMatrix values="0 0 0 0 .36  0 0 0 0 .16  0 0 0 0 .03  -.32 -1.06 -.12 0 1.43" />
        <feDropShadow dx="0" dy="9" stdDeviation="2" flood-color="#fff3bd" />
      </filter>
    </defs>
    <image :href="logo" width="1280" height="960" :clip-path="'url(#' + id + '-badge)'"
      :filter="gold ? 'url(#' + id + '-emboss)' : undefined" />
  </svg>
</template>
