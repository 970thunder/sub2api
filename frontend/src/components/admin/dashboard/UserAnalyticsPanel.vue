<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { CategoryScale, Chart, Filler, LinearScale, LineElement, PointElement, Tooltip } from 'chart.js'
import { Line } from 'vue-chartjs'
import { getAnalytics, type Alert, type Sections, type Snapshot, type Sort, type Trend } from '@/api/admin/userAnalytics'

Chart.register(CategoryScale, LinearScale, LineElement, PointElement, Tooltip, Filler)
const { t, locale } = useI18n()
const router = useRouter()
const tr = (key: string, params: Record<string, number> = {}) => t('admin.dashboard.analytics.' + key, params)
const money = (v: number) => '$' + v.toLocaleString('en-US', {minimumFractionDigits: 2, maximumFractionDigits: v !== 0 && Math.abs(v) < 0.01 ? 8 : 2})
const compact = (n: number) => Number(n).toLocaleString('en-US', { notation: 'compact', maximumFractionDigits: 2 })
const pct = (v: number) => (100 * v).toFixed(1) + '%'
const stamp = (s: string | null) => s ? new Date(s).toLocaleString(locale.value === 'zh' ? 'zh-CN' : 'en-GB', { timeZone: 'Asia/Shanghai', hour12: false }) : '—'
const shanghai = () => new Date(Date.now() + 28800000).toISOString().slice(0, 10)
const today = ref(shanghai())
const offset = (n: number) => new Date(Date.parse(today.value) + n * 86400000).toISOString().slice(0, 10)
const presets = ['today','yesterday','week','month','mtd','ytd','year','custom'] as const
const preset = ref<typeof presets[number]>('year')
const from = ref(offset(-364)), to = ref(today.value)
const draftFrom = ref(from.value), draftTo = ref(to.value)
const invalid = ref(false)
function setPeriod() {
  const d = today.value
  const key = preset.value
  const start = { today:d, yesterday:offset(-1), week:offset(-6), month:offset(-29), mtd:d.slice(0,7)+'-01', ytd:d.slice(0,4)+'-01-01', year:offset(-364), custom:draftFrom.value }[key]
  const end = key === 'yesterday' ? offset(-1) : key === 'custom' ? draftTo.value : d
  invalid.value = !start || !end || start < offset(-729) || start > end || end > d
  if (!invalid.value) {
    from.value = start
    to.value = end
    draftFrom.value = start
    draftTo.value = end
  }
}
const admins = ref(false), combined = ref(false), expanded = ref(false)
const page = ref(1), size = ref(10)
const sorts: Sort[] = ['amount','tokens','requests','balance']
const metrics: Trend[] = ['amount','tokens','requests','active','joined']
const sort = ref<Sort>('amount'), metric = ref<Trend>('amount')
const selected = ref(0), dialog = ref<HTMLDialogElement>()
const refreshKey = ref(0)
const category = ref<Alert | null>(null)
const categories: Alert[] = ['debt','low','quiet','new','surge']
const assetKeys = ['positive','negative','frozen','funded','zeros','debtors','average','median','admin_balance'] as const
const amounts = ['balance','wallet','subscription'] as const
const counts = ['requests','inputs','outputs','writes','reads','tokens'] as const
const filters = computed(() => ({ include_admin: admins.value, combined: combined.value }))
const range = computed(() => ({ ...filters.value, start_date: from.value, end_date: to.value }))
watch([range,sort,size], () => { page.value = 1 }, {flush:'sync'})
watch(range, () => { dialog.value?.close(); selected.value = 0; category.value = null })

function section<K extends keyof Sections>(key: K, params: () => Record<string, number|string|boolean> | null) {
  const data = shallowRef<Snapshot<Sections[K]> | null>(null)
  const error = ref(false)
  let pending: AbortController | undefined
  async function load(force: boolean) {
    pending?.abort()
    data.value = null
    error.value = false
    const query = params()
    if (!query) return
    const ctrl = new AbortController()
    pending = ctrl
    try {
      const res = await getAnalytics(key, { ...query, refresh:force }, ctrl.signal)
      if (!ctrl.signal.aborted) data.value = res
    } catch {
      if (!ctrl.signal.aborted) error.value = true
    }
  }
  watch(params, () => load(false), {immediate:true})
  watch(refreshKey, () => load(true))
  onBeforeUnmount(() => pending?.abort())
  return { data, error, retry: () => load(true) }
}
const { data: overview, error: overviewError, retry: retryOverview } = section('overview', () => filters.value)
const { data: rank, error: rankError, retry: retryRank } = section('ranking', () => ({...range.value, metric:sort.value, page:page.value, size:size.value}))
const { data: trends, error: trendError, retry: retryTrend } = section('trends', () => range.value)
const { data: insights, error: insightError, retry: retryInsights } = section('insights', () => range.value)
const { data: detail, error: detailError, retry: retryDetail } = section('detail', () => selected.value ? {...range.value,user_id:selected.value} : null)
const summary = computed(() => overview.value?.result)
const user = computed(() => detail.value?.result)
const info = computed(() => insights.value?.result)
const pages = computed(() => Math.max(1,Math.ceil((rank.value?.result.total || 0)/size.value)))
const unavailable = computed(() => !!rank.value && to.value < rank.value.since)
const startIndex = computed(() => (page.value - 1) * size.value)
const bars = computed(() => {
  const v = info.value?.concentration
  if (!v || !v.total) return []
  return [v.top1,v.top5,v.top10,v.total-v.top10].map((amount,i) => ({
    name:['Top 1','Top 5','Top 10',tr('other')][i], fraction:amount/v.total,amount
  }))
})
const palette = ['#f43f5e','#94a3b8','#f59e0b','#2dd4bf','#0d9488','#6366f1']
const bands = computed(() => {
  const all = info.value?.bands ?? []
  const total = all.reduce((sum,n)=>sum+n,0)
  let sum = 0
  return all.map((count,i) => {
    const start = sum
    sum += total ? count/total*100 : 0
    return {count, color:palette[i], label:['< $0','$0','> $0 – <5','$5 – <20','$20 – <100','≥ $100'][i], stop:palette[i]+' '+start+'% '+sum+'%'}
  })
})
const alertGroups = computed(() => categories.map(key => {
  const snapshot = insights.value
  const needed = key==='quiet' ? -36 : key==='surge' ? -8 : -6
  const since = key==='surge' ? snapshot?.raw_since : snapshot?.since
  return {key, rows:info.value?.alerts.filter(x=>x.category===key) ?? [], ready:key==='debt'|| (!!since && since<=offset(needed))}
}))
watch(pages, n => { if (rank.value && page.value > n) page.value = n })
const currentAlert = computed(() => alertGroups.value.find(a=>a.key===category.value))
const chart = computed(() => {
  const rows = trends.value?.result.points ?? []
  const sets = [{
    label:tr('now'), data:rows.map(x=>x.current_values?.[metric.value] ?? null),
    borderColor:'#0d9488',backgroundColor:'rgba(20,184,166,.12)',fill:true,borderDash:[] as number[]
  }]
  if (trends.value?.result.compare) sets.push({
    label:tr('compare'),data:rows.map(x=>x.previous_values?.[metric.value] ?? null),
    borderColor:'#94a3b8',backgroundColor:'transparent',fill:false,borderDash:[5,4]
  })
  return {labels:rows.map(x=>x.label),datasets:sets}
})
const chartOptions = {
  responsive:true,maintainAspectRatio:false,plugins:{legend:{display:false}},
  interaction:{mode:'index' as const,intersect:false},
  elements:{point:{radius:2,hoverRadius:5},line:{tension:0.28,borderWidth:2}},
  scales:{y:{beginAtZero:true,grid:{color:'rgba(148,163,184,.16)'},ticks:{maxTicksLimit:5,callback:(v:string|number)=>compact(Number(v))}},x:{grid:{display:false},ticks:{maxRotation:0,maxTicksLimit:7}}}
}
function spark(key: 'active'|'amount') {
  const points = summary.value?.spark?.map(x=>x[key]) ?? []
  const peak = Math.max(...points,0.000001)
  return points.map((y,i)=>[i*100/Math.max(1,points.length-1),28-25*y/peak].join(',')).join(' ')
}
function refresh() {
  today.value=shanghai()
  if (preset.value!=='custom') setPeriod()
  refreshKey.value++
}
async function showUser(id:number) {
  selected.value=id
  await nextTick()
  dialog.value?.showModal()
}
function goUsage() {
  if (!user.value) return
  void router.push({path:'/admin/usage',query:{user_id:String(user.value.id),start_date:from.value,end_date:to.value}})
}
</script>

<template>
  <section class="hy-data min-w-0 space-y-4 text-sm text-gray-900 dark:text-dark-100">
    <div class="bar">
      <div>
        <h2 class="text-lg font-bold">{{ tr('title') }}</h2>
        <p class="note">{{ tr('subtitle') }} <span v-if="overview">· {{ tr('updated') }} {{ stamp(overview.as_of) }}</span></p>
      </div>
      <div class="tools">
        <label><input v-model="admins" type="checkbox"> {{ tr('admins') }}</label>
        <label><input v-model="combined" type="checkbox"> {{ tr('combined') }}</label>
        <button class="action" @click="refresh">↻ {{ tr('refresh') }}</button>
      </div>
    </div>
    <div v-if="summary && overview" class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <button class="card stat text-left" :aria-expanded="expanded" @click="expanded=!expanded">
        <span>{{ tr('net') }} {{ expanded?'−':'＋' }}</span>
        <strong>{{ money(summary.assets.balance) }}</strong>
        <small :class="{'text-rose-500':summary.assets.debtors}">{{ tr('debtors') }} · {{ summary.assets.debtors }}</small>
      </button>
      <div class="card stat">
        <span>{{ tr('monthly') }}</span><strong>{{ money(summary.spend.monthly) }}</strong>
        <small v-if="summary.previous_complete">{{ tr('monthPrev') }} {{ money(summary.spend.previous_month) }}
          <b v-if="summary.spend.previous_month>0" :class="summary.spend.monthly>=summary.spend.previous_month?'text-teal-600':'text-amber-600'">{{ summary.spend.monthly>summary.spend.previous_month?'+':'' }}{{ pct(summary.spend.monthly/summary.spend.previous_month-1) }}</b>
        </small>
        <small v-else>{{ tr(summary.monthly_complete?'noCompare':'monthPart') }}</small>
        <svg viewBox="0 0 100 30" aria-hidden="true"><polyline :points="spark('amount')" /></svg>
      </div>
      <div class="card stat">
        <span>{{ tr('annual') }}</span><strong>{{ money(summary.spend.annual) }}</strong>
        <small :class="{'text-amber-600 dark:text-amber-400':overview.partial}">{{ tr('history') }} {{ overview.since>offset(-364)?overview.since:offset(-364) }}</small>
      </div>
      <div class="card stat">
        <span>{{ tr('active30') }}</span>
        <strong>{{ summary.spend.active }} <em class="text-base not-italic opacity-60">/ {{ summary.assets.users }}</em></strong>
        <small>{{ summary.active_complete?tr('rate')+' '+pct(summary.spend.active/(summary.assets.users||1)):tr('monthPart') }}</small>
        <svg viewBox="0 0 100 30" aria-hidden="true"><polyline :points="spark('active')" /></svg>
      </div>
      <dl v-if="expanded" class="card col-span-full grid grid-cols-2 gap-4 p-5 sm:grid-cols-3">
        <div v-for="k in assetKeys" :key="k"><dt>{{ tr(k) }}</dt><dd>{{ ['zeros','funded','debtors'].includes(k)?summary.assets[k]:money(summary.assets[k]) }}</dd></div>
      </dl>
    </div>
    <button v-else class="state" :disabled="!overviewError" @click="retryOverview">{{ overviewError?tr('error')+' · '+tr('retry'):tr('loading') }}</button>

    <div class="card min-w-0 overflow-hidden">
      <div class="bar p-4">
        <div><h3>{{ tr('rank') }}</h3><p class="note">{{ from }} — {{ to }} · {{ tr(combined?'combinedHint':'walletHint') }}</p></div>
        <div class="tools">
          <select v-model="preset" :aria-label="tr('range')" @change="preset!=='custom' && setPeriod()">
            <option v-for="k in presets" :key="k" :value="k">{{ tr(k) }}</option>
          </select>
          <template v-if="preset==='custom'">
            <input v-model="draftFrom" :aria-label="tr('range')+' 1'" type="date" :min="offset(-729)" :max="today">
            <input v-model="draftTo" :aria-label="tr('range')+' 2'" type="date" :min="draftFrom" :max="today">
            <button class="action" @click="setPeriod">{{ tr('apply') }}</button>
          </template>
        </div>
      </div>
      <p v-if="invalid" class="notice">{{ tr('invalid') }}</p>
      <div class="px-4 pb-3">
        <div class="switches">
          <button v-for="k in sorts" :key="k" :aria-pressed="sort===k" @click="sort=k">{{ tr(k) }}</button>
        </div>
        <p v-if="sort==='balance'" class="note mt-2">{{ tr('balanceHint') }}</p>
      </div>
      <p v-if="rank?.partial" class="notice">{{ unavailable?tr('unavailable'):tr('partial')+' '+rank.since }}</p>
      <button v-if="!rank" class="state" :disabled="!rankError" @click="retryRank">{{ rankError?tr('error')+' · '+tr('retry'):tr('loading') }}</button>
      <template v-else>
        <div class="max-h-[36rem] overflow-auto">
          <table class="w-full whitespace-nowrap text-right text-xs">
            <thead class="sticky top-0 bg-gray-50 dark:bg-dark-900">
              <tr><th>{{ tr('rankNo') }}</th><th class="text-left">{{ tr('user') }}</th>
                <th v-for="k in sorts" :key="k" :class="{accent:sort===k}">{{ tr(k) }}</th><th>{{ tr('share') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(row,i) in rank.result.rows" :key="row.id" class="cursor-pointer hover:bg-gray-50 dark:hover:bg-dark-700" @click="showUser(row.id)">
                <td><span class="badge" :data-rank="startIndex+i+1">{{ startIndex+i+1 }}</span></td>
                <td class="text-left"><button class="person" :title="row.name" @click.stop="showUser(row.id)">{{ row.name }}</button><span class="note">#{{ row.id }}</span></td>
                <td :class="{accent:sort==='amount'}">{{ unavailable?'—':money(row.amount) }}</td>
                <td :title="String(row.tokens)" :class="{accent:sort==='tokens'}">{{ unavailable?'—':compact(row.tokens) }}</td>
                <td :class="{accent:sort==='requests'}">{{ unavailable?'—':row.requests.toLocaleString() }}</td>
                <td :class="row.balance<0?'text-rose-500':sort==='balance'?'accent':''">{{ money(row.balance) }}</td>
                <td><div class="flex items-center justify-end gap-2"><div class="track w-16"><i :style="{width:pct(row.share)}"/></div>{{ rank.result.amount?pct(row.share):'—' }}</div></td>
              </tr>
            </tbody>
          </table>
          <p v-if="!rank.result.rows.length" class="state">{{ tr('empty') }}</p>
        </div>
        <div class="bar p-4 text-xs">
          <span>{{ tr('total',{n:rank.result.total}) }} · {{ tr('amount') }} {{ unavailable?'—':money(rank.result.amount) }}</span>
          <div class="tools">
            <select v-model.number="size" :aria-label="tr('size')"><option v-for="n in [10,20,50]" :key="n" :value="n">{{ n }}</option></select>
            <button class="action" :aria-label="tr('prev')" :disabled="page===1" @click="page--">‹</button>
            {{ page }} / {{ pages }}
            <button class="action" :aria-label="tr('next')" :disabled="page>=pages" @click="page++">›</button>
          </div>
        </div>
      </template>
    </div>

    <div class="card p-4">
      <div class="bar">
        <div><h3>{{ tr('trend') }}</h3><p v-if="trends" class="note"><span class="accent">━ {{ tr('now') }}</span> · {{ trends.result.compare?'┄ '+tr('compare'):tr('noCompare') }}</p></div>
        <div class="switches"><button v-for="k in metrics" :key="k" :aria-pressed="metric===k" @click="metric=k">{{ tr(k) }}</button></div>
      </div>
      <button v-if="!trends" class="state" :disabled="!trendError" @click="retryTrend">{{ trendError?tr('error')+' · '+tr('retry'):tr('loading') }}</button>
      <div v-else-if="to>=trends.since" class="mt-4 h-56"><Line :data="chart" :options="chartOptions" :aria-label="tr(metric)" /></div>
      <p v-else class="state">{{ tr('unavailable') }}</p>
    </div>
    <button v-if="!info" class="state" :disabled="!insightError" @click="retryInsights">{{ insightError?tr('error')+' · '+tr('retry'):tr('loading') }}</button>
    <template v-else>
      <div class="grid gap-4 lg:grid-cols-2">
        <div class="card p-5">
          <div class="bar"><h3>{{ tr('bands') }}</h3><span class="text-xs text-rose-500">{{ tr('debt') }} {{ money(info.debt) }}</span></div>
          <div class="mt-5 flex flex-wrap items-center justify-evenly gap-5">
            <div class="ring-chart" :style="{background:'conic-gradient('+bands.map(b=>b.stop).join(',')+')'}">
              <div class="bg-white dark:bg-dark-800"><b class="text-xl">{{ info.bands.reduce((a,b)=>a+b,0) }}</b><small>{{ tr('people') }}</small></div>
            </div>
            <div class="grid min-w-32 flex-1 gap-2 text-xs">
              <div v-for="band in bands" :key="band.label" class="flex items-center gap-2"><i class="h-2 w-2 rounded-full" :style="{background:band.color}"/>{{ band.label }}<b class="ml-auto">{{ band.count }}</b></div>
            </div>
          </div>
        </div>
        <div class="card p-5">
          <div class="bar"><h3>{{ tr('concentration') }}</h3><span class="note">{{ from }} — {{ to }}</span></div>
          <div v-for="b in bars" :key="b.name" class="mt-4">
            <div class="mb-1 flex gap-3 text-xs"><span>{{ b.name }}</span><span class="note ml-auto">{{ money(b.amount) }}</span><b>{{ pct(b.fraction) }}</b></div>
            <div class="track"><i :style="{width:pct(b.fraction)}"/></div>
          </div>
          <p v-if="!bars.length" class="state">{{ tr('empty') }}</p>
        </div>
      </div>

      <div class="card p-4">
        <div class="bar"><h3>{{ tr('watch') }}</h3><span class="note">{{ tr('watchNote') }}</span></div>
        <div class="mt-4 grid grid-cols-2 gap-2 sm:grid-cols-5">
          <button v-for="(group,i) in alertGroups" :key="group.key" class="watch" :aria-pressed="category===group.key" @click="category=category===group.key?null:group.key">
            <span class="flex items-center gap-2"><i class="h-2 w-2 shrink-0 rounded-full" :style="{background:palette[[0,2,3,4,5][i]]}"/>{{ tr(group.key) }}</span>
            <strong class="mt-1 block" :class="group.ready?'text-xl':'text-xs'">{{ group.ready?group.rows.length:tr('waiting') }}</strong>
          </button>
        </div>
        <div v-if="currentAlert" class="mt-3">
          <p class="note mb-2">{{ tr(currentAlert.key+'Note') }}</p>
          <div v-if="currentAlert.ready && currentAlert.rows.length" class="max-h-64 overflow-auto">
            <button v-for="r in currentAlert.rows" :key="r.id" class="flex w-full items-center gap-3 rounded-lg p-2 text-xs hover:bg-gray-50 dark:hover:bg-dark-700" @click="showUser(r.id)">
              <span class="truncate">{{ r.name }}</span><span class="note">#{{ r.id }}</span>
              <b class="ml-auto shrink-0">{{ category==='low'?r.value.toFixed(1)+' '+tr('days'):category==='new'?r.value:money(r.value) }}</b>
            </button>
          </div>
          <p v-else class="state">{{ tr(currentAlert.ready?'empty':'waiting') }}</p>
        </div>
      </div>
    </template>
    <dialog ref="dialog" :aria-label="tr('details')" class="drawer bg-white text-gray-900 dark:bg-dark-800 dark:text-white" @close="selected=0" @click.self="dialog?.close()">
      <div class="min-h-full p-6">
        <div class="bar"><h3>{{ tr('details') }}</h3><button class="action" :aria-label="tr('close')" @click="dialog?.close()">✕</button></div>
        <button v-if="!detail" class="state" :disabled="!detailError" @click="retryDetail">{{ detailError?tr('error')+' · '+tr('retry'):tr('loading') }}</button>
        <div v-else-if="user" class="mt-6 space-y-5">
          <div><h3 class="break-all">{{ user.name }} <span class="note">#{{ user.id }}</span></h3><p class="note">{{ tr(user.status==='active'?'enabled':'disabled') }} · {{ tr('registered') }} {{ stamp(user.created_at) }}</p></div>
          <div class="note">{{ from }} — {{ to }}<p v-if="detail.partial" class="text-amber-600">{{ tr('partial') }} {{ detail.since }}</p></div>
          <dl class="grid grid-cols-2 gap-5">
            <div v-for="k in amounts" :key="k"><dt>{{ tr(k) }}</dt><dd>{{ k!=='balance' && to<detail.since?'—':money(user[k]) }}</dd></div>
            <div v-for="k in counts" :key="k"><dt>{{ tr(k) }}</dt><dd>{{ to<detail.since?'—':user[k].toLocaleString() }}</dd></div>
          </dl>
          <p>{{ tr('last') }} · {{ stamp(user.last_used) }}</p>
          <p class="note">{{ tr('raw') }} {{ detail.raw_since || '—' }}</p>
          <button class="action w-full" :disabled="!detail.raw_since || to<detail.raw_since" @click="goUsage">{{ tr('usage') }} →</button>
        </div>
        <p v-else class="state">{{ tr('empty') }}</p>
      </div>
    </dialog>
  </section>
</template>

<style scoped>
.hy-data { font-variant-numeric:tabular-nums; }
.bar { @apply flex flex-wrap items-center justify-between gap-3; }
.tools { @apply flex flex-wrap items-center gap-3 text-xs; }
.tools label { @apply flex cursor-pointer items-center gap-1.5; }
.tools input[type=checkbox] { accent-color:#0d9488; }
.action,select,input[type=date] { @apply rounded-lg border border-gray-200 bg-white px-3 py-2 text-xs font-medium dark:border-dark-600 dark:bg-dark-800; }
.action:hover:not(:disabled) { @apply border-teal-500 text-teal-600 dark:text-teal-400; }
button:disabled { @apply cursor-default opacity-60; }
h3 { @apply text-sm font-semibold; }
.note,small,dt { @apply text-xs font-normal text-gray-500 dark:text-dark-300; }
dd { @apply mt-1 break-words font-semibold; }
.stat { @apply relative flex min-w-0 flex-col items-start gap-2 overflow-hidden p-4; }
.stat span { @apply text-xs font-medium text-gray-600 dark:text-dark-200; }
.stat strong { @apply z-10 w-full break-words text-lg font-bold tracking-tight sm:text-xl; }
.stat small { @apply z-10; }
.stat svg { @apply pointer-events-none absolute right-3 top-2 hidden w-12 stroke-teal-500 opacity-60 md:block;fill:none;stroke-width:2.5; }
.stat[aria-expanded=true] { @apply ring-1 ring-teal-500; }
.stat[aria-expanded]:hover { @apply border-teal-400; }
.state { @apply block w-full py-8 text-center text-xs text-gray-500 dark:text-dark-300; }
.notice { @apply bg-amber-50 px-4 py-2 text-xs text-amber-800 dark:bg-amber-500/10 dark:text-amber-300; }
.switches { @apply inline-flex flex-wrap gap-1 rounded-xl bg-gray-100 p-1 dark:bg-dark-900; }
.switches button { @apply rounded-lg px-2 py-2 text-xs font-medium text-gray-600 dark:text-dark-300 sm:px-3; }
.switches [aria-pressed=true] { @apply bg-white text-teal-700 shadow-sm dark:bg-dark-700 dark:text-teal-300; }
th,td { @apply border-t border-gray-100 px-4 py-2 dark:border-dark-700; }
th { @apply py-3 font-medium text-gray-500 dark:text-dark-300; }
.person { @apply block max-w-40 truncate text-left font-semibold hover:underline sm:max-w-64; }
.accent { @apply font-semibold text-teal-700 dark:text-teal-300; }
.badge { @apply inline-flex h-6 min-w-6 items-center justify-center rounded-lg font-semibold; }
.badge[data-rank="1"] { @apply bg-amber-100 text-amber-800; }
.badge[data-rank="2"] { @apply bg-slate-200 text-slate-700; }
.badge[data-rank="3"] { @apply bg-orange-100 text-orange-800; }
.track { @apply h-1.5 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700; }
.track i { @apply block h-full rounded-full bg-gradient-to-r from-teal-500 to-cyan-400; }
.ring-chart { @apply grid h-36 w-36 place-items-center rounded-full; }
.ring-chart div { @apply flex h-28 w-28 flex-col items-center justify-center rounded-full; }
.watch { @apply rounded-xl border border-gray-200 p-3 text-left text-xs hover:border-teal-500 dark:border-dark-600; }
.watch[aria-pressed=true] { @apply border-teal-500 bg-teal-500/5; }
.drawer { margin:0 0 0 auto; width:min(100%,420px); height:100dvh; max-height:100dvh; max-width:100%; border:0; padding:0; }
.drawer::backdrop { background:rgba(15,23,42,.4); }
@media (prefers-reduced-motion:no-preference) {
  .drawer[open] {animation:enter .2s ease-out;}
  @keyframes enter {from {transform:translateX(30px);opacity:0;}}
}
</style>
