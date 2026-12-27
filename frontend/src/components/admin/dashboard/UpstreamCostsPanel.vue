<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getUpstreamCosts, type CostReport, type CostRow, type Scope } from '@/api/admin/upstreamCosts'
import { amount, dimensions, groupCosts, type Dimension, type Total } from './upstreamTotals'

const { t } = useI18n()
const label = (key: string, params: Record<string, string | number> = {}) => t('admin.dashboard.upstreamCosts.' + key, params)
const common = (key: string) => t('admin.dashboard.analytics.' + key)
const shanghai = (offset = 0) => new Date(Date.now() + 28800000 + offset * 86400000).toISOString().slice(0, 10)
const periods = ['today', 'yesterday', 'week', 'month', 'custom'] as const
const period = ref<typeof periods[number]>('today')
const start = ref(shanghai())
const end = ref(start.value)
const draftStart = ref(start.value)
const draftEnd = ref(end.value)
const invalid = ref(false)
const report = shallowRef<CostReport>()
const status = ref<'loading' | 'ready' | 'error'>('loading')
const scope = ref<Scope | 'all'>('wallet')
const excludeFallback = ref(false)
const onlyToken = ref(false)
const host = ref('')
const model = ref('')
const dimension = ref<Dimension>('host')
const page = ref(1)
const size = 10
const wallet = computed(() => scope.value === 'wallet')
const population = computed(() => (report.value?.rows ?? []).filter(r => scope.value === 'all' || r.scope === scope.value))
const hosts = computed(() => [...new Set(population.value.map(r => r.host || '?'))].sort())
const byHost = computed(() => population.value.filter(r => !host.value || (r.host || '?') === host.value))
const models = computed(() => [...new Set(byHost.value.map(r => r.model))].sort())
const view = computed(() => groupCosts(byHost.value.filter(r => (!model.value || r.model === model.value) && (!excludeFallback.value || !r.fallback) && (!onlyToken.value || r.kind === 'token')), dimension.value, wallet.value))
const totals = computed(() => view.value.summary)
const pages = computed(() => Math.ceil(view.value.groups.length / size))
const visible = computed(() => view.value.groups.slice((page.value - 1) * size, page.value * size))
watch([dimension, scope, host, model, report, excludeFallback, onlyToken], () => { page.value = 1 })
watch(hosts, values => { if (!values.includes(host.value)) host.value = '' })
watch(models, values => { if (!values.includes(model.value)) model.value = '' })

let controller: AbortController | undefined
async function load(refresh = false) {
  const key = period.value
  const from = key === 'custom' ? draftStart.value : shanghai({ today: 0, yesterday: -1, week: -6, month: -29 }[key])
  const to = key === 'custom' ? draftEnd.value : key === 'yesterday' ? from : shanghai()
  invalid.value = !from || !to || from > to || to > shanghai() || Date.parse(to) - Date.parse(from) > 30 * 86400000
  if (invalid.value) return
  start.value = draftStart.value = from
  end.value = draftEnd.value = to
  controller?.abort()
  controller = new AbortController()
  const { signal } = controller
  status.value = 'loading'
  try {
    const result = await getUpstreamCosts(from, to, refresh, signal)
    if (signal.aborted) return
    report.value = result
    status.value = 'ready'
  } catch {
    if (!signal.aborted) status.value = 'error'
  }
}
onMounted(() => load())
onUnmounted(() => controller?.abort())

const count = (n: number) => n.toLocaleString('en-US')
const comparable = (v: Total) => v.requests > v.unchecked
const cost = (v: Total) => comparable(v) ? amount(v.cost) : '—'
const gap = (v: Total) => comparable(v) ? amount(v.gap) : '—'
const margin = (v: Total) => v.matched > 0 ? (Number(v.gap) / Number(v.matched) * 100).toFixed(1) + '%' : '—'
const factor = (v: Total) => v.matched > 0 ? (Number(v.cost) / Number(v.matched)).toFixed(3) + '×' : '—'
const tone = (v: Total) => v.gap < 0 ? 'loss' : v.gap > 0 ? 'gain' : ''
const name = (value: string | null, id: number | null) => (value || label('missing')) + (id ? ' #' + id : '')
function title(r: CostRow) {
  switch (dimension.value) {
    case 'host': return r.host || label('unknown')
    case 'day': return r.day
    case 'model': return r.model
    case 'account': return name(r.account_name, r.account_id)
    case 'group': return name(r.group_name, r.group_id)
    case 'rates': return r.requested === r.model ? r.model : r.requested + ' → ' + r.model
  }
}
function drill(r: CostRow) {
  if (dimension.value === 'host') {
    host.value = r.host || '?'
    dimension.value = 'model'
  } else {
    model.value = r.model
    dimension.value = 'rates'
  }
}
</script>

<template>
  <section class="costs card min-w-0 space-y-4 p-4 sm:p-5">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-lg font-bold">{{ label('title') }}</h2>
        <p>{{ label('subtitle') }}</p>
      </div>
      <div class="tools">
        <select v-model="scope" :aria-label="label('scope')">
          <option v-for="s in ['wallet', 'subscription', 'admin', 'other', 'all']" :key="s" :value="s">{{ label(s) }}</option>
        </select>
        <select v-model="period" :aria-label="common('range')" @change="period !== 'custom' && load()">
          <option v-for="key in periods" :key="key" :value="key">{{ common(key) }}</option>
        </select>
        <button :disabled="status === 'loading'" @click="load(true)">↻ {{ common('refresh') }}</button>
      </div>
    </header>
    <div v-if="period === 'custom'" class="tools">
      <input v-model="draftStart" type="date" :aria-label="label('from')" :max="shanghai()" />
      <input v-model="draftEnd" type="date" :aria-label="label('to')" :max="shanghai()" />
      <button @click="load()">{{ common('apply') }}</button>
    </div>
    <p v-if="invalid" role="alert" class="loss">{{ label('invalid') }}</p>
    <p v-if="status === 'loading'" role="status">{{ common('loading') }}</p>
    <div v-else-if="status === 'error'" role="alert">{{ common('error') }} <button @click="load(true)">{{ common('retry') }}</button></div>
    <p v-else-if="report?.overflow" role="alert">{{ label('overflow') }}</p>
    <template v-else-if="report">
      <div class="tools">
        <select v-model="host" :aria-label="label('host')">
          <option value="">{{ label('allHosts') }}</option>
          <option v-for="h in hosts" :key="h" :value="h">{{ h === '?' ? label('unknown') : h }}</option>
        </select>
        <select v-model="model" :aria-label="label('model')">
          <option value="">{{ label('allModels') }}</option>
          <option v-for="m in models" :key="m" :value="m">{{ m }}</option>
        </select>
        <button v-if="host || model" @click="host = ''; model = ''; dimension = 'host'">{{ label('reset') }}</button>
        <label class="flex items-center gap-2 text-xs">
          <input v-model="excludeFallback" type="checkbox" /> {{ label('excludeFallback') }}
        </label>
        <label class="flex items-center gap-2 text-xs">
          <input v-model="onlyToken" type="checkbox" /> {{ label('onlyToken') }}
        </label>
        <p class="sm:ml-auto">{{ start }}{{ start === end ? '' : ' — ' + end }} · {{ common('updated') }} {{ new Date(report.as_of).toLocaleTimeString('en-GB', {timeZone: 'Asia/Shanghai'}) }}</p>
      </div>
      <p v-if="report.since && start <= report.since" class="warn">{{ label('partial', {date: report.since}) }}</p>
      <div v-if="!totals.requests" class="py-5 text-center">{{ onlyToken ? label('noToken') : excludeFallback && population.length ? label('noPrice') : common('empty') }}</div>
      <template v-else>
        <div class="grid grid-cols-2 gap-2 md:grid-cols-4">
          <div class="stat">
            {{ label(wallet ? 'charged' : 'nominal') }}<strong>{{ amount(totals.charged) }}</strong>
            <span>{{ count(totals.requests) }} {{ common('requests') }}</span>
          </div>
          <div class="stat">
            {{ label('cost') }}<strong>{{ cost(totals) }}</strong>
            <span>{{ label('coverage', { n: count(totals.requests - totals.unchecked), total: count(totals.requests) }) }}</span>
          </div>
          <template v-if="wallet">
            <div class="stat">
              {{ label('gap') }}<strong :class="tone(totals)">{{ gap(totals) }}</strong>
              <span>{{ label('matched') }} {{ amount(totals.matched) }}</span>
            </div>
            <div class="stat">
              {{ label('margin') }}<strong :class="tone(totals)">{{ margin(totals) }}</strong>
              <span>{{ label('breakEven') }} {{ factor(totals) }}</span>
            </div>
          </template>
          <template v-else>
            <div class="stat">{{ common('tokens') }}<strong>{{ count(totals.tokens) }}</strong></div>
            <div class="stat">{{ label('exclusions') }}<strong>{{ count(totals.unchecked) }}</strong></div>
          </template>
        </div>
        <div class="space-y-1">
          <p v-if="!wallet">{{ label('noMargin') }}</p>
          <p v-if="totals.history" class="warn">{{ label('historyNote', {n: count(totals.history)}) }}</p>
          <p v-if="totals.snapshot">{{ label('snapshotNote', {n: count(totals.snapshot)}) }}</p>
          <p v-if="totals.fluxFlash">{{ label('fluxFlashNote', { n: count(totals.fluxFlash) }) }}</p>
          <p v-if="totals.fixed" class="warn">{{ label('fixedNote', { n: count(totals.fixed) }) }}</p>
          <p v-if="totals.neighbor" class="warn">{{ label('neighborNote', { n: count(totals.neighbor) }) }}</p>
          <p v-if="totals.unchecked" class="warn">{{ label('unchecked', {n: count(totals.unchecked)}) }}</p>
          <p v-if="totals.fallback">{{ label('fallback', {n: count(totals.fallback)}) }}</p>
          <p v-if="totals.adjusted">{{ label('adjusted', {n: count(totals.adjusted)}) }}</p>
          <details>
            <summary>{{ label('diagnostics') }}</summary>
            <p>{{ label('formula') }} {{ label('notes') }}</p>
            <p>{{ label('compare') }} {{ label('breakHint') }}</p>
          </details>
        </div>
        <div class="tools">
          <button v-for="key in dimensions" :key="key" :aria-pressed="dimension === key" @click="dimension = key">{{ label(key) }}</button>
          <p v-if="dimension !== 'day'" class="sm:ml-auto">{{ label(wallet ? 'sort' : 'sortCost') }}</p>
        </div>
        <div class="overflow-x-auto">
          <table>
            <thead>
              <tr>
                <th>{{ label(dimension) }}</th><th>{{ label('count') }}</th>
                <th>{{ label(wallet ? 'charged' : 'nominal') }}</th>
                <th>{{ label('cost') }}</th>
                <th v-if="wallet">{{ label('gap') }}</th>
                <th v-if="wallet">{{ label('margin') }}</th>
                <th>{{ label('base') }}</th><th>{{ label('original') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="{ key, first, stats } in visible" :key="key">
                <th scope="row">
                  <button v-if="dimension === 'host' || dimension === 'model'" class="link" :aria-label="label('drill', { name: title(first) })" @click="drill(first)">{{ title(first) }} →</button>
                  <template v-else>{{ title(first) }}</template>
                  <template v-if="dimension === 'rates'">
                    <p>{{ first.host || label('unknown') }} · {{ name(first.account_name, first.account_id) }} · {{ name(first.group_name, first.group_id) }}</p>
                    <p>{{ label('rateInfo', { user: first.user_rate, rate: first.rate }) }}</p>
                    <p v-if="first.kind !== 'token' && first.kind !== 'unsupported'">
                      {{ label(first.kind) }} {{ first.tier || '' }}
                      <template v-if="first.unit_price && first.factor">
                        · {{ label('fixedEquation', { quantity: count(stats.images + stats.calls), price: '$' + Number(first.unit_price), conversion: first.conversion }) }}
                      </template>
                    </p>
                    <p v-if="first.group_price && first.source !== 'groupPrice' && stats.fixed" class="warn">
                      {{ label('differentPrice', { price: '$' + Number(first.group_price) }) }}
                    </p>
                    <p :class="{warn: first.source !== 'snapshot' && first.source !== 'groupPrice'}">
                      {{ label(first.source) }}
                      <template v-if="first.declared_rate && first.factor">
                        · {{ label('equation', { declared: first.declared_rate, conversion: first.conversion, factor: first.factor }) }}
                      </template>
                    </p>
                  </template>
                  <p v-if="stats.fallback" :class="{warn: stats.fallback === stats.requests}">{{ label('fallbackCount', {n: count(stats.fallback)}) }}</p>
                  <p v-if="stats.unchecked" class="warn">{{ label('warnings', {n: count(stats.unchecked)}) }}</p>
                </th>
                <td :data-title="label('count')">
                  {{ count(stats.requests) }}
                  <p v-if="stats.tokens || !(stats.images || stats.calls)">{{ count(stats.tokens) }}</p>
                  <p v-if="stats.images">{{ label('imageCount', { n: count(stats.images) }) }}</p>
                  <p v-if="stats.calls">{{ label('callCount', { n: count(stats.calls) }) }}</p>
                </td>
                <td :data-title="label(wallet ? 'charged' : 'nominal')">{{ amount(stats.charged) }}
                  <p v-if="wallet && stats.unchecked">{{ label('matched') }} {{ amount(stats.matched) }}</p>
                </td>
                <td :data-title="label('cost')">
                  {{ cost(stats) }}
                  <p v-if="stats.fixed">{{ label('fixedCount', { n: count(stats.fixed) }) }}</p>
                </td>
                <td v-if="wallet" :data-title="label('gap')" :class="tone(stats)" class="font-semibold">{{ gap(stats) }}</td>
                <td v-if="wallet" :data-title="label('margin')" :class="tone(stats)">{{ margin(stats) }}<p>{{ label('breakEven') }} {{ factor(stats) }}</p></td>
                <td :data-title="label('base')">{{ amount(stats.base) }}</td>
                <td :data-title="label('original')">{{ amount(stats.original) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="pages > 1" class="tools justify-end">
          <button :disabled="page <= 1" @click="page--">{{ common('prev') }}</button>
          {{ page }} / {{ pages }}
          <button :disabled="page >= pages" @click="page++">{{ common('next') }}</button>
        </div>
      </template>
    </template>
  </section>
</template>

<style scoped>
.costs { @apply text-sm tabular-nums text-gray-900 dark:text-gray-100; container-type: inline-size; }
.tools { @apply flex min-w-0 flex-wrap items-center gap-2; }
p, span { @apply text-xs font-normal leading-5 text-gray-500 dark:text-gray-400; }
button, select, input[type=date] { @apply max-w-full rounded-lg border border-gray-200 bg-transparent px-3 py-2 text-xs dark:border-dark-600 dark:bg-dark-800; }
button:enabled:hover, button[aria-pressed=true] { @apply border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300; }
button:disabled { @apply opacity-40; }
.stat { @apply rounded-xl bg-gray-50 p-3 text-xs dark:bg-dark-800; overflow-wrap:anywhere; }
strong { @apply my-1 block text-lg font-bold md:text-xl; }
summary { @apply cursor-pointer text-xs font-medium leading-6; }
table { @apply w-full text-right text-xs; }
th,td { @apply whitespace-nowrap border-b border-gray-100 px-2 py-3 dark:border-dark-700; }
th:first-child { @apply min-w-40 whitespace-normal text-left; overflow-wrap:anywhere; }
thead { @apply bg-gray-50 text-gray-600 dark:bg-dark-800 dark:text-gray-300; }
.link { @apply border-0 bg-transparent p-0 text-left font-semibold text-primary-700 dark:text-primary-300; }
.loss { @apply text-rose-700 dark:text-rose-400; }
.gain { @apply text-emerald-700 dark:text-emerald-400; }
.warn { @apply text-amber-700 dark:text-amber-400; }
@container (max-width: 760px) {
  table, tbody { display:block; }
  thead { display:none; }
  tr { @apply mb-3 grid grid-cols-2 gap-2 rounded-xl border border-gray-200 p-3 dark:border-dark-700; }
  th:first-child { @apply col-span-2 min-w-0 p-0 pb-2; }
  td { @apply whitespace-normal border-0 p-0 text-left; overflow-wrap:anywhere; }
  td::before { content:attr(data-title); @apply block text-gray-500 dark:text-gray-400; }
}
</style>
