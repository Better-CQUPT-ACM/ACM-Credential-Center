<script setup lang="ts">
import { useId } from 'vue'
import ClubBadge from './ClubBadge.vue'

defineProps<{ opened: boolean }>()
const id = useId() + '-'
const paint = (name: string) => 'url(#' + id + name + ')'
</script>

<template>
  <div class="envelope-pocket" :class="{ opened }" aria-hidden="true">
    <!-- 背板与前片之间由外层放置信纸。 -->
    <svg class="back" viewBox="0 0 560 224" fill="none">
      <defs>
        <linearGradient :id="id + 'inside'" x2="0" y2="1">
          <stop stop-color="#21493a" />
          <stop offset=".48" stop-color="#0d332a" />
          <stop offset="1" stop-color="#051d19" />
        </linearGradient>
        <linearGradient :id="id + 'thread'" x1="0" y1=".15" x2="1" y2=".7">
          <stop stop-color="#ab8341" />
          <stop offset=".17" stop-color="#f4d795" />
          <stop offset=".33" stop-color="#bd9954" />
          <stop offset=".52" stop-color="#f7dc93" />
          <stop offset=".72" stop-color="#9d7839" />
          <stop offset=".9" stop-color="#dfc183" />
          <stop offset="1" stop-color="#976e33" />
        </linearGradient>
        <filter :id="id + 'fibre'" x="0" y="0" width="100%" height="100%" color-interpolation-filters="sRGB">
          <feTurbulence type="fractalNoise" baseFrequency=".68 .92" numOctaves="3" seed="27" stitchTiles="stitch" />
          <feColorMatrix type="saturate" values="0" />
          <feComponentTransfer>
            <feFuncR type="linear" slope="3" intercept="-1" />
            <feFuncG type="linear" slope="3" intercept="-1" />
            <feFuncB type="linear" slope="3" intercept="-1" />
          </feComponentTransfer>
        </filter>
        <pattern :id="id + 'grain'" width="112" height="112" patternUnits="userSpaceOnUse">
          <rect width="112" height="112" fill="white" :filter="paint('fibre')" />
        </pattern>
        <filter :id="id + 'shadow'" x="-25%" y="-30%" width="150%" height="170%">
          <feDropShadow dx="0" dy="9" stdDeviation="10" flood-color="#261c08" flood-opacity=".23" />
        </filter>
        <filter :id="id + 'fold-shadow'" x="-10%" y="-30%" width="120%" height="150%">
          <feDropShadow dx="0" dy="-2" stdDeviation="3" flood-color="#021912" flood-opacity=".46" />
        </filter>
      </defs>
      <rect y="1" width="560" height="223" rx="7" :fill="paint('inside')" :filter="paint('shadow')" />
      <rect y="1" width="560" height="223" rx="7" class="texture" :fill="paint('grain')" />
      <path d="M7 35V11Q7 8 10 8H550Q553 8 553 11V35" :stroke="paint('thread')" stroke-width=".8" />
    </svg>

    <svg viewBox="0 0 560 224" fill="none">
      <defs>
        <linearGradient :id="id + 'sides'" x2=".94" y2=".65">
          <stop stop-color="#275c4a" />
          <stop offset=".22" stop-color="#194b3d" />
          <stop offset=".55" stop-color="#0e3c32" />
          <stop offset=".78" stop-color="#184b3b" />
          <stop offset="1" stop-color="#0e372d" />
        </linearGradient>
        <path :id="id + 'pocket'" d="M2 3L91 76L214 154Q224 160 239 160H321Q336 160 346 154L469 76L558 3Q560 5 560 8V217Q560 224 553 224H7Q0 224 0 217V8Q0 5 2 3Z" />
        <path :id="id + 'side-edge'" d="M2 3L91 76L214 154Q224 160 239 160H321Q336 160 346 154L469 76L558 3" />
      </defs>
      <use :href="'#' + id + 'pocket'" :fill="paint('sides')" :filter="paint('fold-shadow')" />
      <use :href="'#' + id + 'pocket'" class="texture" :fill="paint('grain')" />
      <use :href="'#' + id + 'side-edge'" stroke="#7ba88d" stroke-opacity=".45" />
      <path d="M7 217V16L87 82L218 165H342L473 82L553 16V217" :stroke="paint('thread')" stroke-width="1.1" />
      <path d="M11 216V24L85 85L216 169H344L475 85L549 24V216" :stroke="paint('thread')" stroke-width=".6" />
    </svg>

    <svg class="front" viewBox="0 0 560 224" fill="none">
      <defs>
        <radialGradient :id="id + 'face'" cx=".42" cy="0" r=".92">
          <stop stop-color="#2d6550" />
          <stop offset=".45" stop-color="#1b5040" />
          <stop offset=".78" stop-color="#114134" />
          <stop offset="1" stop-color="#0d362c" />
        </radialGradient>
        <path :id="id + 'flap'" d="M1 220L247 124Q280 111 313 124L559 220Q558 224 552 224H8Q2 224 1 220Z" />
      </defs>
      <use :href="'#' + id + 'flap'" :fill="paint('face')" :filter="paint('fold-shadow')" />
      <use :href="'#' + id + 'flap'" :fill="paint('grain')" class="texture" />
      <path d="M2 220L247 124Q280 111 313 124L558 220" stroke="#7fa18b" stroke-opacity=".68" />
      <path d="M26 217L249 130Q280 118 311 130L534 217Z" :stroke="paint('thread')" stroke-width="1.1" />
      <path d="M46 213L251 133Q280 122 309 133L514 213Z" :stroke="paint('thread')" stroke-width=".6" />
    </svg>

    <svg class="seal" viewBox="0 0 560 224" fill="none">
      <defs>
        <linearGradient :id="id + 'gold'" x1=".14" y1="0" x2=".86" y2="1">
          <stop stop-color="#87521e" />
          <stop offset=".11" stop-color="#f4d27b" />
          <stop offset=".22" stop-color="#ffeaaa" />
          <stop offset=".4" stop-color="#d3a04a" />
          <stop offset=".58" stop-color="#a9661f" />
          <stop offset=".75" stop-color="#f4cd73" />
          <stop offset=".89" stop-color="#bd812c" />
          <stop offset="1" stop-color="#754217" />
        </linearGradient>
        <linearGradient :id="id + 'rim'" x1=".23" y1=".03" x2=".7" y2="1">
          <stop stop-color="#84501b" />
          <stop offset=".28" stop-color="#b87827" />
          <stop offset=".63" stop-color="#e7b35c" />
          <stop offset=".86" stop-color="#fff1b8" />
          <stop offset="1" stop-color="#e4ad47" />
        </linearGradient>
        <radialGradient :id="id + 'honey'" cx=".34" cy=".23" r=".78">
          <stop stop-color="#f6d17d" />
          <stop offset=".45" stop-color="#e4b256" />
          <stop offset=".83" stop-color="#c28b39" />
          <stop offset="1" stop-color="#ac712d" />
        </radialGradient>
        <filter :id="id + 'wax-shadow'" x="-35%" y="-30%" width="170%" height="180%">
          <feDropShadow dx="0" dy="5" stdDeviation="4" flood-color="#07160e" flood-opacity=".58" />
        </filter>
        <path :id="id + 'wax'" d="M-2-42C5-44 9-40 15-40S24-38 28-34C34-30 33-27 37-23C42-19 40-14 42-9C45-3 42 2 42 7C43 14 39 16 37 22C34 29 31 28 28 33C25 38 18 38 14 41C8 44 4 41-2 42C-9 44-13 40-18 39C-25 38-27 33-31 30C-37 26-36 21-40 16C-44 11-41 6-43 1C-45-6-41-10-41-15C-39-21-36-21-33-27C-31-32-25-33-22-37C-17-41-11-39-8-41Z" />
      </defs>
      <g transform="translate(280 137) scale(1.1)">
        <use :href="'#' + id + 'wax'" y="2" fill="#75421a" :filter="paint('wax-shadow')" />
        <use :href="'#' + id + 'wax'" :fill="paint('gold')" :stroke="paint('rim')" />
        <circle r="38.4" :fill="paint('rim')" :stroke="paint('gold')" stroke-width="1.8" />
        <circle r="36.4" :fill="paint('gold')" stroke="#9d6424" stroke-width=".65" />
        <circle r="33.5" :fill="paint('honey')" :stroke="paint('rim')" stroke-width="2.3" />
        <ClubBadge x="-33" y="-33" width="66" height="66" gold />
        <use :href="'#' + id + 'wax'" :fill="paint('grain')" class="texture" />
      </g>
    </svg>
  </div>
</template>

<style scoped>
.envelope-pocket {
  position: absolute;
  inset: auto 0 0;
  width: 100%;
  aspect-ratio: 560 / 224;
  pointer-events: none;
  user-select: none;
}
.envelope-pocket > svg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
  z-index: 2;
  stroke-width: 1;
}
.envelope-pocket > .back { z-index: 0 }
.texture { mix-blend-mode: soft-light; opacity: .44 }
.front { transform-origin: 50% 100% }
.seal { transform-origin: 50% 61.16% }
.opened .front { transform: perspective(840px) rotateX(-47deg) }
.opened .seal { opacity: 0 }
@media (prefers-reduced-motion: no-preference) {
  .opened .front { animation: unfold 1.25s cubic-bezier(.42, 0, .25, 1) }
  .opened .seal { animation: release .69s cubic-bezier(.38, 0, .22, 1) }
  @keyframes unfold {
    0%, 16% { transform: perspective(840px) rotateX(0); filter: brightness(1) }
    27% { transform: perspective(840px) rotateX(-9deg); filter: brightness(1.08) }
    56% { transform: perspective(840px) rotateX(-94deg); filter: brightness(.72) }
    85% { transform: perspective(840px) rotateX(-36deg); filter: brightness(1.04) }
    100% { transform: perspective(840px) rotateX(-47deg); filter: brightness(1) }
  }
  @keyframes release {
    0% { opacity: 1; transform: none }
    21% { transform: translateY(1%) rotate(-5deg) scale(.97) }
    46% {
      transform: perspective(480px) translate(-1%, -4%) rotateY(-26deg) rotateX(-12deg) rotate(-8deg) scale(1.13);
      filter: drop-shadow(3px 7px 4px #06221966);
    }
    66% {
      opacity: 1;
      transform: perspective(480px) translate(1%, -9%) rotateY(8deg) rotateX(8deg) rotate(7deg) scale(1.2);
      filter: drop-shadow(0 14px 9px #06221955);
    }
    100% { opacity: 0; transform: perspective(480px) translate(9%, -23%) rotateY(61deg) rotate(29deg) scale(1.1) }
  }
}
</style>
