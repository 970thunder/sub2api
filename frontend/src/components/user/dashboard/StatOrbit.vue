<template>
  <div class="hy-art" :class="'hy-orb-' + name" aria-hidden="true">
    <svg viewBox="0 0 100 100">
      <defs>
        <radialGradient :id="`b${id}`" cx=".34" cy=".18" r=".83">
          <stop stop-color="white" />
          <stop offset=".22" stop-color="var(--orb-a)" />
          <stop offset=".65" stop-color="var(--orb-b)" />
          <stop offset="1" stop-color="var(--orb-d)" />
        </radialGradient>
        <radialGradient :id="`light${id}`">
          <stop stop-color="var(--orb-b)" stop-opacity=".36" />
          <stop offset="1" stop-color="var(--orb-b)" stop-opacity="0" />
        </radialGradient>
      </defs>
      <circle cx="51" cy="54" r="49" :fill="`url(#light${id})`" />
      <ellipse cx="54" cy="88" rx="32" ry="6" :fill="`url(#light${id})`" />
      <g transform="rotate(-12 50 50)">
        <ellipse cx="50" cy="54" rx="47" ry="15" stroke="var(--orb-a)" opacity=".57" fill="none" />
        <circle cx="51" cy="52" r="31" :fill="`url(#b${id})`" stroke="var(--orb-a)" />
        <path
          transform="translate(30 30) scale(1.7)"
          :d="paths[name]"
          stroke="white"
          fill="#ffffff26"
          stroke-linecap="round"
          stroke-linejoin="round"
          stroke-width="1.7"
        />
        <path d="M3 54a47 15 0 0094 0" stroke="var(--orb-a)" stroke-width="1.2" fill="none" />
        <circle cx="19" cy="65" r="4" :fill="`url(#b${id})`" />
        <circle cx="84" cy="26" r="5.5" :fill="`url(#b${id})`" />
        <path d="M24 17l1.4 5L31 24l-5.6 1.4L24 31l-1.3-5.6L17 24l5.6-2Z" fill="var(--orb-a)" />
      </g>
    </svg>
  </div>
</template>
<script setup lang="ts">
import { useId } from 'vue'
import { paths } from './visuals'
defineProps<{ name: 'key' | 'chart' | 'dollar' }>()
const id = useId()
</script>
