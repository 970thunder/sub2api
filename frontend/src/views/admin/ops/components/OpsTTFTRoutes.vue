<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { opsAPI, type OpsTTFTRoute } from '@/api/admin/ops'

const props = defineProps<{ platform: string; groupId: number | null }>()
const { t } = useI18n()
const open = ref(false)
const ranges = ['30m', '1h', '1d'] as const
const range = ref<(typeof ranges)[number]>('1h')
const rows = ref<OpsTTFTRoute[]>([])
const loading = ref(false)
const failed = ref(false)
let pending: AbortController | undefined

async function load() {
  pending?.abort()
  rows.value = []
  failed.value = false
  loading.value = open.value
  if (!open.value) return
  const controller = new AbortController()
  pending = controller
  try {
    const data = await opsAPI.getOpenAITokenStats({
      breakdown: 'account',
      time_range: range.value,
      platform: props.platform || undefined,
      group_id: props.groupId ?? undefined
    }, { signal: controller.signal })
    if (!controller.signal.aborted) rows.value = data.routes ?? []
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

watch([open, range, () => props.groupId, () => props.platform], load)
onBeforeUnmount(() => pending?.abort())
</script>

<template>
  <section class="min-w-0 rounded-2xl border border-gray-200 bg-white text-sm dark:border-dark-700 dark:bg-dark-800">
    <button class="flex w-full items-center justify-between gap-3 px-5 py-4 text-left font-semibold text-gray-900 dark:text-white" type="button" :aria-expanded="open" @click="open = !open">
      {{ t('admin.ops.ttftRoutes.title') }}
      <span class="text-lg text-gray-500" aria-hidden="true">{{ open ? '−' : '+' }}</span>
    </button>
    <div v-if="open" class="px-5 pb-5 text-gray-600 dark:text-dark-300">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-3">
        <p class="max-w-2xl text-xs">{{ t('admin.ops.ttftRoutes.hint') }}</p>
        <div class="flex flex-wrap gap-1">
          <button v-for="r in ranges" :key="r" type="button" :aria-pressed="r === range" class="rounded-lg px-3 py-2 text-xs" :class="r === range ? 'bg-primary-600 text-white' : 'bg-gray-100 dark:bg-dark-700'" @click="range = r">
            {{ t('admin.ops.timeRange.' + r) }}
          </button>
          <button type="button" class="px-2 text-xs font-medium text-primary-600 dark:text-primary-400" :disabled="loading" @click="load">
            {{ t('admin.ops.ttftRoutes.refresh') }}
          </button>
        </div>
      </div>
      <p v-if="loading || failed || !rows.length" role="status" class="py-4 text-center">
        {{ t(loading ? 'admin.ops.ttftRoutes.loading' : failed ? 'admin.ops.ttftRoutes.error' : 'admin.ops.ttftRoutes.empty') }}
      </p>
      <div v-else class="max-h-96 overflow-auto rounded-xl border border-gray-100 dark:border-dark-700">
        <table class="w-full whitespace-nowrap text-right text-xs tabular-nums">
          <thead class="sticky top-0 bg-gray-50 dark:bg-dark-900">
            <tr>
              <th class="p-3 text-left">{{ t('admin.ops.ttftRoutes.group') }}</th>
              <th class="p-3 text-left">{{ t('admin.ops.ttftRoutes.account') }}</th>
              <th class="p-3 text-left">{{ t('admin.ops.ttftRoutes.model') }}</th>
              <th class="p-3 text-left">{{ t('admin.ops.ttftRoutes.tier') }}</th>
              <th class="p-3">{{ t('admin.ops.ttftRoutes.samples') }}</th>
              <th class="p-3">P50 (s)</th>
              <th class="p-3">P95 (s)</th>
              <th class="p-3">{{ t('admin.ops.ttftRoutes.slow') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="(row, i) in rows" :key="i">
              <td class="p-3 text-left">
                <div class="min-w-24 max-w-40 whitespace-normal break-words font-medium text-gray-900 sm:truncate dark:text-white" :title="row.group_name?.trim()">
                  {{ row.group_id == null ? t('admin.ops.ttftRoutes.ungrouped') : row.group_name?.trim() || t('admin.ops.ttftRoutes.unknownGroup') }}
                </div>
                <span v-if="row.group_id != null" class="mt-0.5 block text-[11px] text-gray-500 dark:text-dark-400">#{{ row.group_id }}</span>
              </td>
              <td class="p-3 text-left">
                <div class="min-w-36 max-w-52 whitespace-normal break-words font-medium text-gray-900 sm:truncate dark:text-white" :title="row.account_name?.trim()">
                  {{ row.account_name?.trim() || t('admin.ops.ttftRoutes.unknownAccount') }}
                </div>
                <span class="mt-0.5 block text-[11px] text-gray-500 dark:text-dark-400">#{{ row.account_id }}</span>
              </td>
              <td class="p-3 text-left font-medium">{{ row.model }}</td>
              <td class="p-3 text-left">{{ row.tier || '—' }} / {{ row.effort || '—' }}</td>
              <td class="p-3">{{ row.samples }}</td>
              <td class="p-3">{{ (row.p50_ms / 1000).toFixed(2) }}</td>
              <td class="p-3 font-semibold" :class="{ 'text-red-600 dark:text-red-400': row.p95_ms >= 30000 }">{{ (row.p95_ms / 1000).toFixed(2) }}</td>
              <td class="p-3">{{ row.slow }} · {{ (100 * row.slow / row.samples).toFixed(1) }}%</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>
