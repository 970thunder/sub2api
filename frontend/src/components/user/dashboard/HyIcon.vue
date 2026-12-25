<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    stroke="currentColor"
    stroke-width="1.75"
    :fill="duo ? 'currentColor' : 'none'"
    fill-opacity=".16"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path :d="paths[name]" />
    <path v-if="slashed" d="M3 3L21 21" />
  </svg>
</template>
<script setup lang="ts">
import { paths } from './visuals'
withDefaults(defineProps<{ name: keyof typeof paths; size?: number; duo?: boolean; slashed?: boolean }>(), {
  size: 20
})
</script>
