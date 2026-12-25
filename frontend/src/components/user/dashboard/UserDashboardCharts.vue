<template>
  <div class="hy-bar">
    <h2>{{ t('dashboard.console.analysis') }}</h2>
    <div class="hy-period">
      <DateRangePicker
        :start-date="startDate"
        :end-date="endDate"
        @update:startDate="$emit('update:startDate', $event)"
        @update:endDate="$emit('update:endDate', $event)"
        @change="$emit('dateRangeChange', $event)"
      >
        <template #icon><HyIcon name="date" :size="16" /></template>
        <template #chevron="{ open }">
          <HyIcon name="down" :size="14" class="transition-transform" :class="{ 'rotate-180': open }" />
        </template>
      </DateRangePicker>
      <Select
        :model-value="granularity"
        :options="[
          { value: 'day', label: t('dashboard.day') },
          { value: 'hour', label: t('dashboard.hour') }
        ]"
        @update:model-value="$emit('update:granularity', $event)"
        @change="$emit('granularityChange')"
        :aria-label="t('dashboard.granularity')"
      >
        <template #chevron="{ open }">
          <HyIcon name="down" :size="14" class="transition-transform" :class="{ 'rotate-180': open }" />
        </template>
      </Select>
      <button class="hy-refresh" :disabled="loading" @click="$emit('refresh')">
        <HyIcon name="refresh" :size="15" />{{ t('common.refresh') }}
      </button>
    </div>
  </div>
  <div class="hy-charts">
    <div class="hy-panel">
      <div class="hy-top">
        <h3>{{ t(metrics[metric].heading) }}</h3>
        <div class="hy-pills">
          <button
            v-for="(m, i) in metrics"
            :key="m.key"
            :class="{ active: i === metric }"
            :aria-pressed="i === metric"
            @click="metric = i"
          >
            {{ t(m.label) }}
          </button>
        </div>
      </div>
      <div class="hy-graph" ref="graph">
        <svg
          :key="metric"
          class="hy-linegraph"
          :viewBox="`0 0 ${width} 192`"
          preserveAspectRatio="none"
          role="img"
          :aria-label="t(metrics[metric].heading)"
        >
          <defs>
            <linearGradient :id="uid" x2="0" y2="1">
              <stop stop-color="var(--chart)" stop-opacity=".42" />
              <stop offset="1" stop-color="var(--chart)" stop-opacity="0" />
            </linearGradient>
          </defs>
          <g v-for="i in [0, 1, 2, 3, 4]" :key="i">
            <path :d="`M45 ${159 - i * 32.5}H${width - 27}`" stroke="var(--edge)" stroke-dasharray="4 5" />
            <text v-if="peak || !i" x="0" :y="163 - i * 32.5">{{ axis((i * ceiling) / 4) }}</text>
          </g>
          <template v-if="points.length">
            <path :d="path + ' V159H51Z'" :fill="`url(#${uid})`" />
            <path
              class="hy-anim"
              :d="path"
              fill="none"
              stroke="var(--chart)"
              stroke-width="3"
              stroke-linecap="round"
            />
            <g v-for="(pt, i) in points" :key="i">
              <text v-if="pt.tick" :x="pt.x" y="184" text-anchor="middle">{{ pt.tick }}</text>
              <circle
                v-if="points.length <= 31 || i === current"
                :cx="pt.x"
                :cy="pt.y"
                r="3.7"
                fill="var(--bg)"
                stroke="var(--chart)"
                stroke-width="2.5"
              />
            </g>
            <g
              v-if="marker"
              :transform="`translate(${Math.max(0, Math.min(width - bubbleWidth - 5, marker.x - bubbleWidth / 2 - 5))} ${marker.y - 35})`"
              pointer-events="none"
            >
              <rect rx="8" :width="bubbleWidth" height="25" fill="var(--chart)" />
              <text :x="bubbleWidth / 2" y="17" text-anchor="middle" class="hy-tip">
                {{ label(marker.value) }}
              </text>
            </g>
            <rect
              v-for="(pt, i) in points"
              :key="'hover' + i"
              :x="Math.max(0, pt.x - dx / 2)"
              :width="Math.min(width, pt.x + dx / 2) - Math.max(0, pt.x - dx / 2)"
              y="0"
              height="164"
              fill="transparent"
              @pointerenter="hover = i"
              @pointerleave="hover = null"
            >
              <title>{{ pt.detail }}</title>
            </rect>
          </template>
        </svg>
        <div v-if="!loading && !points.length" class="hy-empty">
          <span>{{ t('dashboard.noDataAvailable') }}</span>
        </div>
      </div>
      <div v-if="loading" class="hy-chart-loading"><LoadingSpinner /></div>
    </div>
    <div class="hy-panel">
      <div class="hy-top">
        <h3>{{ t('dashboard.modelDistribution') }}</h3>
        <span>{{ t('dashboard.console.byTokens') }}</span>
      </div>
      <div class="hy-piebody">
        <div class="hy-pie">
          <svg viewBox="0 0 180 180" aria-hidden="true">
            <circle v-if="!total" cx="90" cy="90" r="75" stroke="var(--edge)" stroke-width="19" fill="none" />
            <circle
              v-for="part in visibleParts"
              :key="part.model"
              cx="90"
              cy="90"
              r="75"
              fill="none"
              pathLength="100"
              :stroke="part.tone"
              stroke-width="19"
              :stroke-linecap="part.gap ? 'round' : 'butt'"
              :stroke-dasharray="`${part.percent - part.gap} 100`"
              :stroke-dashoffset="-part.offset - part.gap / 2"
              transform="rotate(-90 90 90)"
            >
              <title>{{ part.detail }}</title>
            </circle>
          </svg>
          <div class="hy-center">
            <b>{{ compact(total) }}</b
            ><small>{{ t('dashboard.console.total') }}</small>
          </div>
        </div>
        <ul v-if="parts.length" class="hy-legend">
          <li v-for="part in parts" :key="part.model" :title="part.detail">
            <i :style="{ background: part.tone }"></i>
            <div class="truncate">{{ part.model }}</div>
            <b>{{ compact(part.total_tokens) }}</b
            ><span>{{ Math.round(part.percent) }}%</span>
          </li>
        </ul>
        <div v-else class="hy-empty">{{ t('dashboard.noDataAvailable') }}</div>
      </div>
      <div v-if="loading" class="hy-chart-loading"><LoadingSpinner /></div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useId, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import type { TrendDataPoint, ModelStat } from '@/types'
import HyIcon from './HyIcon.vue'
import { compact, curve } from './visuals'
const props = defineProps<{
  loading: boolean
  startDate: string
  endDate: string
  granularity: string
  trend: TrendDataPoint[]
  models: ModelStat[]
}>()
defineEmits([
  'update:startDate',
  'update:endDate',
  'update:granularity',
  'dateRangeChange',
  'granularityChange',
  'refresh'
])
const { t } = useI18n()

const metrics = [
  { key: 'total_tokens', label: 'dashboard.tokens', heading: 'dashboard.console.tokens' },
  { key: 'requests', label: 'dashboard.requests', heading: 'dashboard.console.requests' },
  { key: 'actual_cost', label: 'dashboard.console.spend', heading: 'dashboard.console.cost' }
] as const
const metric = ref(0)
const hover = ref<number | null>(null)
const uid = useId()
const values = computed(() => props.trend.map((p) => p[metrics[metric.value].key] || 0))
const peak = computed(() => Math.max(0, ...values.value))
const ceiling = computed(() => {
  if (!peak.value) return 1
  const magnitude = 10 ** Math.floor(Math.log10(peak.value))
  return (Math.ceil((peak.value / magnitude) * 2) * magnitude) / 2
})
const graph = ref<HTMLDivElement>()
const width = ref(680)
let observer: ResizeObserver | undefined
onMounted(() => {
  if (!graph.value || typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(([entry]) => {
    const w = Math.round(entry.contentRect.width)
    width.value = w >= 620 && w <= 740 ? 680 : Math.max(w, 275)
  })
  observer.observe(graph.value)
})
onBeforeUnmount(() => observer?.disconnect())
const dx = computed(() => (width.value - 86) / Math.max(1, values.value.length - 1))
const path = computed(() => curve(values.value, 51, 159, dx.value, 130 / ceiling.value))
const label = (v: number) =>
  metric.value === 2 ? '$' + v.toFixed(v > 0 && v < 0.01 ? 4 : 2) : compact(+v.toFixed(2))
const axis = (v: number) => {
  const amount = compact(+v.toPrecision(3)).replace(/\.0+(?=[KMB])/, '')
  return metric.value === 2 ? '$' + amount : amount
}
const points = computed(() => {
  const count = props.granularity === 'hour' ? 85 : 55
  const step = Math.ceil(
    props.trend.length / Math.max(2, Math.min(7, Math.floor((width.value - 40) / count)))
  )
  return props.trend.map((p, i) => {
    const date = props.granularity === 'hour' ? p.date.slice(5, 13).replace('T', ' ') : p.date.slice(5, 10)
    const detail = [
      p.date,
      `Token ${p.total_tokens}`,
      `${t('dashboard.input')} ${p.input_tokens} · ${t('dashboard.output')} ${p.output_tokens}`,
      `${t('dashboard.cache')} ${p.cache_creation_tokens + p.cache_read_tokens}`,
      `${t('dashboard.requests')} ${p.requests}`,
      charges(p)
    ].join('\n')
    return {
      x: 51 + i * dx.value,
      y: 159 - (values.value[i] * 130) / ceiling.value,
      value: values.value[i],
      detail,
      tick: i % step === 0 ? date.replace('-', '/') : ''
    }
  })
})
const current = computed(() => hover.value ?? points.value.length - 1)
const marker = computed(() => points.value[current.value])
const bubbleWidth = computed(() => Math.max(70, label(marker.value?.value || 0).length * 8 + 14))
const charges = (p: TrendDataPoint | ModelStat) =>
  `${t('dashboard.actual')} $${(p.actual_cost ?? 0).toFixed(4)} / ${t('dashboard.standard')} $${(p.cost ?? 0).toFixed(4)}`
const total = computed(() => props.models.reduce((sum, m) => sum + m.total_tokens, 0))
const parts = computed(() => {
  let offset = 0
  return [...props.models]
    .sort((a, b) => b.total_tokens - a.total_tokens)
    .map((m, i) => {
      const percent = total.value ? (m.total_tokens * 100) / total.value : 0
      const tone =
        ['var(--chart)', 'var(--secondary)', 'var(--aux)', 'var(--extra)'][i] || `hsl(${i * 137.5} 60% 60%)`
      const detail = `${m.model} · ${m.total_tokens} Token · ${t('dashboard.requests')} ${m.requests}\n${charges(m)}`
      const part = { ...m, percent, tone, detail, offset, gap: percent > 5.4 && percent < 100 ? 5.4 : 0 }
      offset += percent
      return part
    })
})
const visibleParts = computed(() => parts.value.filter((p) => p.percent > 0))
</script>
