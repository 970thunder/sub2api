<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { apiClient } from '@/api/client'
import { useAppStore } from '@/stores/app'
interface EventRow {
  id: number
  kind: string
  user_id?: number
  actor?: number
  occurred: string
  credits: number
  before_balance: number | null
  after_balance: number | null
  cash: number | null
  bonus: number
  currency: string
  paid_at: string | null
  note?: string
  channel: string
  historic: boolean
  revision: number
  reason?: string
  ref?: number
  pending: boolean
  cash_pending: boolean
  delivery?: string
}
interface Month {
  month: string
  first_day: string
  last_day: string
  received: number
  outgoing: number
  redeemed: number
  online: number
  net: number
  issued: number
  payments: number
  events: number
}
interface Book {
  first_event: string | null
  monthly: Month[]
  cashflow: { kind: string; currency: string; cash: number; n: number }[]
  selected_totals: { credits: number; cash: number; pending: number }
  received: number
  net: number
  expenses: number
  refunds: number
  issued: number
  estimated: number
  pending: number
  unconfirmed: number
  legacy_unclassified: number
  legacy_unclassified_count: number
  refund_unknown: number
  series: { day: string; net: number; issued: number }[]
  groups: { kind: string; n: number; credits: number; bonus: number }[]
  rows: EventRow[]
  total: number
  foreign: { currency: string; amount: number }[]
  alerts: (EventRow & { summary?: string })[]
  audit: { actor: number; action: string; detail: string; created_at: string }[]
  rates: { credit: number | null; cost: number | null }
}
interface CostLine {
  host: string | null
  model: string
  charged: number
  cost: number
  unchecked: number
  fixed: number
}
interface Costs extends CostLine {
  rows: CostLine[]
  overflow: boolean
  since: string
}
interface Settings {
  enabled: boolean
  app_id: string
  recipient: string
  configured: boolean
  daily: boolean
  threshold: number
  generation: number
  credit: number | null
  cost: number | null
  queue: { id: number; event_id: number; state: string; attempts: number; result: string }[]
}
const app = useAppStore(),
  root = '/admin/finance/'
const kinds: Record<string, string> = {
  ny_draw:'元旦红包赠送',ny_gift:'年度礼包赠送',ny_coupon:'专属券赠额（计入订单）',ny_recovery:'活动奖励追回',
  online: '在线充值',
  admin: '管理员调整',
  redeem: '兑换码',
  transfer: '返利转入',
  signup: '初始额度',
  expense: '支出',
  refund: '退款',
  failed: '退款异常',
  alert: '核对提醒',
  daily: '经营日报',
  pending: '待核',
}
const states: Record<string, string> = {
  sent: '已发送',
  queued: '待发送',
  cancelled: '已取消',
  failed: '失败',
}
const channels: Record<string, string> = {
  pending: '待核',
  wechat: '微信',
  alipay: '支付宝',
  aipay: 'AI付',
  offline: '线下收款',
  gift: '赠送',
  test: '测试',
  compensation: '补偿',
  correction: '纠错',
  server: '服务器',
  fee: '手续费',
  upstream: '上游充值',
  other: '其他',
}
const date = (n = 0) => new Date(Date.now() + 28800000 - n * 86400000).toISOString().slice(0, 10)
const stamp = (s: string) => new Date(s).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false })
const money = (n: number) =>
  '¥' + Number(n).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
const num = (n: number) => Number(n).toLocaleString('zh-CN', { maximumFractionDigits: 8 })
const tab = ref('总览'),
  tabs = ['总览', '账本', '成本', '消息', '审计', '设置']
const start = ref(date().slice(0, 4) + '-01-01'),
  end = ref(date()),
  draftStart = ref(start.value),
  draftEnd = ref(end.value),
  basis = ref<'paid' | 'occurred'>('occurred'),
  kind = ref(''),
  uid = ref(''),
  page = ref(1),
  selected = ref<number[]>([])
const book = ref<Book>(),
  cost = ref<Costs>(),
  settings = ref<Settings>(),
  busy = ref(false),
  saving = ref(false),
  error = ref(''),
  masked = ref(false)
const modal = ref(''),
  entry = ref<EventRow>(),
  amount = ref(''),
  reason = ref(''),
  paid = ref(date()),
  channel = ref('server'),
  secret = ref(''),
  requestID = ref('')
const days = (a: string, b: string) => (Date.parse(b) - Date.parse(a)) / 86400000 + 1
const span = computed(() => days(start.value, end.value))
const monthly = computed(() => span.value > 45)
const trend = computed(() => monthly.value
  ? book.value?.monthly.map(m => ({ day: m.month, net: m.net })) ?? []
  : book.value?.series ?? [])
const trendMax = computed(() => Math.max(1, ...trend.value.map(d => Math.abs(d.net))))
const cashSources = computed(() => book.value?.cashflow.filter(x => x.currency === 'CNY' && x.cash !== 0)
  .sort((a, b) => b.cash - a.cash) ?? [])
const rangeError = computed(() => {
  if (!draftStart.value || !draftEnd.value) return '请选择开始和结束日期'
  const count = days(draftStart.value, draftEnd.value)
  if (!Number.isFinite(count) || count < 1) return '开始日期不能晚于结束日期'
  if (draftEnd.value > date()) return '结束日期不能晚于北京时间今天'
  return count > 366 ? '一次最多查看 366 天，可直接选择完整自然年' : ''
})
const changed = computed(() => draftStart.value !== start.value || draftEnd.value !== end.value)
function presets() {
  const today = date()
  const year = Number(today.slice(0, 4))
  const month = Number(today.slice(5, 7)) - 1
  const iso = (m: number, d = 1) => new Date(Date.UTC(year, m, d)).toISOString().slice(0, 10)
  return [
    ['今日', today, today], ['近 7 天', date(6), today], ['近 30 天', date(29), today],
    ['本月', iso(month), today], ['上月', iso(month - 1), iso(month, 0)],
    ['本季', iso(month - month % 3), today], ['今年', iso(0), today],
    ['去年', iso(-12), iso(0, 0)], ['近 365 天', date(364), today],
  ]
}
const partialCost = computed(() => !cost.value?.since || cost.value.since.slice(0, 10) > start.value)
const margin = computed(() => {
  const r = book.value?.rates,
    c = cost.value
  return c && !partialCost.value && !c.overflow && c.charged != null && c.cost != null && r?.credit && r?.cost
    ? c.charged * r.credit - c.cost * r.cost
    : null
})
const selectedRows = computed(
  () =>
    book.value?.rows.filter((x) => selected.value.includes(x.id) && x.kind === 'redeem' && x.cash_pending) || [],
)
const writeable = (r: EventRow) => r.cash_pending || r.revision > 0
let seq = 0
function range(from = draftStart.value, to = draftEnd.value) {
  draftStart.value = from
  draftEnd.value = to
  if (rangeError.value) return
  start.value = from
  end.value = to
  goPage(1)
}
function goPage(value: number) {
  page.value = value
  void load()
}
function filter(k: string, mode: 'paid' | 'occurred' = 'occurred', m?: Month) {
  kind.value = k
  basis.value = mode
  uid.value = ''
  page.value = 1
  if (m) {
    start.value = draftStart.value = m.first_day
    end.value = draftEnd.value = m.last_day
  }
  tab.value = '账本'
}
function changeBasis(mode: 'paid' | 'occurred') {
  basis.value = mode
  if (mode === 'paid' && kind.value === 'pending') kind.value = ''
  goPage(1)
}
async function load() {
  const i = ++seq
  busy.value = true
  error.value = ''
  selected.value = []
  cost.value = undefined
  const params = {
    start_date: start.value,
    end_date: end.value,
    page: tab.value === '账本' ? page.value : 1,
    kind: tab.value === '账本' ? kind.value : '',
    basis: tab.value === '账本' ? basis.value : 'occurred',
    user: tab.value === '账本' && uid.value ? uid.value : '0',
  }
  try {
    if (tab.value === '设置') {
      const res = await apiClient.get<Settings>(root + 'settings')
      if (seq === i) settings.value = res.data
    } else {
      const res = await apiClient.get<Book>(root + 'book', { params })
      if (seq !== i) return
      book.value = res.data
      if (tab.value === '成本') {
        const c = await apiClient.get<Costs>(root + 'book', { params: { ...params, view: 'cost' } })
        if (seq === i) cost.value = c.data
      }
    }
  } catch (err) {
    const status = (err as { status?: number }).status
    const messages: Record<number, string> = {
      0: '网络连接中断或请求超时，请检查网络后重试。',
      400: '请检查日期范围和用户编号，日期最多可选 366 天。',
      401: '登录状态已过期，请重新登录。',
      403: '需要管理员登录才能查看财务数据。',
      429: '请求过于频繁，请稍后重试。',
    }
    if (seq === i) error.value = messages[status ?? -1] ||
      (tab.value === '成本' ? '成本查询暂未完成，请稍后重试或缩短区间。' : '暂时无法读取财务数据，请稍后重试。')
  } finally {
    if (seq === i) busy.value = false
  }
}
watch(tab, () => {
  secret.value = ''
  void load()
})
onMounted(load)
function open(op: string, r?: EventRow) {
  entry.value = r
  amount.value = r?.kind === 'redeem' ? String(r.cash ?? r.credits) : String(r?.cash ?? '')
  paid.value = r?.paid_at ? new Date(Date.parse(r.paid_at) + 28800000).toISOString().slice(0, 10) : date()
  reason.value = ''
  modal.value = op
  requestID.value = crypto.randomUUID()
}
async function submit(op: string, payload: object) {
  if (saving.value) return
  saving.value = true
  try {
    await apiClient.post(root + op, payload)
    secret.value = ''
    modal.value = ''
    app.showSuccess('已保存')
    await load()
  } catch {
    app.showError('保存失败，可能已有其他人核对过该笔。请刷新后确认。')
  } finally {
    saving.value = false
  }
}
function record() {
  const x = { day: paid.value, reason: reason.value, amount: amount.value }
  if (modal.value === '支出')
    return submit('expense', { ...x, channel: channel.value, label: requestID.value })
  if (modal.value === '批量核对')
    return submit('batch', { ...x, items: selectedRows.value.map(({ id, revision }) => ({ id, revision })) })
  return submit('confirm', { ...x, id: entry.value?.id, revision: entry.value?.revision })
}
function saveSettings() {
  const s = settings.value
  if (!s) return
  if (s.enabled && !window.confirm('启用后，新财务事件将发往当前飞书收件人。请核对群或用户编号。')) return
  return submit('settings', {
    enabled: s.enabled,
    daily: s.daily,
    app_id: s.app_id,
    recipient: s.recipient,
    secret: secret.value,
    threshold: String(s.threshold),
    credit: String(s.credit ?? ''),
    cost: String(s.cost ?? ''),
    generation: s.generation,
  })
}
function csv() {
  const rows = (book.value?.rows || []).map((r) => [
    r.id,
    stamp(r.occurred),
    kinds[r.kind],
    r.user_id,
    r.credits,
    r.cash ?? '待核或不适用',
    r.currency,
    r.paid_at ? stamp(r.paid_at) : '',
    r.actor,
    r.ref,
  ])
  const body = [
    ['流水', '时间', '类型', '用户', '额度', '现金', '币种', '付款日', '操作人', '关联编号'],
    ...rows,
  ]
    .map((row) => row.map((v) => '"' + String(v ?? '').replace(/"/g, '""') + '"').join(','))
    .join('\r\n')
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob(['\uFEFF' + body], { type: 'text/csv;charset=utf-8' }))
  a.download = 'HyModel-' + start.value + '-p' + page.value + '.csv'
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 3000)
}
</script>

<template>
  <AppLayout>
    <main class="fin" :class="{ masked }">
      <header class="spread">
        <div>
          <small>HYMODEL / FINANCE</small>
          <h1>财务中心</h1>
        </div>
        <div class="tools">
          <button @click="masked = !masked">{{ masked ? '显示金额' : '隐藏金额' }}</button
          ><button :disabled="busy" @click="load">{{ busy ? '读取中…' : '刷新' }}</button
          ><button class="accent" @click="open('支出')">＋ 支出</button>
        </div>
      </header>
      <nav>
        <button v-for="name in tabs" :key="name" :aria-pressed="name === tab" @click="tab = name">
          {{ name }}
        </button>
      </nav>
      <form v-if="tab !== '设置'" class="filters" @submit.prevent="range()">
        <div class="tools shortcuts">
          <button v-for="[label, from, to] in presets()" :key="label" type="button"
            :aria-pressed="start === from && end === to" @click="range(from, to)">{{ label }}</button>
        </div>
        <div class="tools dates">
          <label>从<input v-model="draftStart" type="date" aria-label="开始日期" :max="date()" required /></label>
          <label>至<input v-model="draftEnd" type="date" aria-label="结束日期" :max="date()" required /></label>
          <button class="accent" :disabled="!!rangeError || !changed">应用日期</button>
          <small aria-live="polite">{{ start }} 至 {{ end }} · 共 {{ span }} 天 · 北京时间，含首尾</small>
        </div>
        <p v-if="rangeError" class="warn" role="alert">{{ rangeError }}</p>
        <p v-else-if="changed">日期尚未应用，下方仍显示原区间数据。</p>
      </form>
      <p v-if="error" role="alert" class="warn">{{ error }} <button @click="load">重试</button></p>
      <div v-else-if="busy" role="status" class="skeleton">{{ tab === '成本' ? '正在分段汇总可用成本明细…' : '正在读取财务数据…' }}</div>
      <template v-else-if="tab === '设置' && settings">
        <section>
          <h2>飞书自建应用</h2>
          <p>仅通知启用后的新事件。消息不包含用户邮箱、备注或完整兑换码。先确认机器人已加入目标群。</p>
          <form class="grid2" @submit.prevent="saveSettings">
            <label
              >应用 ID<input v-model.trim="settings.app_id" placeholder="cli_…" :required="settings.enabled"
            /></label>
            <label
              >应用密钥<input
                v-model.trim="secret"
                type="password"
                autocomplete="new-password"
                :placeholder="settings.configured ? '已加密保存，留空保留' : '服务端加密保存'"
                :required="settings.enabled && !settings.configured"
            /></label>
            <label
              >群 chat_id 或个人 open_id<input
                v-model.trim="settings.recipient"
                placeholder="oc_… / ou_…"
                :required="settings.enabled"
            /></label>
            <label
              >大额提醒阈值（额度）<input v-model="settings.threshold" inputmode="decimal" required
            /></label>
            <label
              >每单位消费额度折合人民币<input
                v-model="settings.credit"
                inputmode="decimal"
                placeholder="不填则不估算毛利"
            /></label>
            <label
              >每单位上游成本折合人民币<input
                v-model="settings.cost"
                inputmode="decimal"
                placeholder="Hub 已折算，勿重复除以 10"
            /></label>
            <label class="tools"><input v-model="settings.enabled" type="checkbox" />启用飞书外发</label
            ><label class="tools"
              ><input v-model="settings.daily" type="checkbox" />每日 08:00 生成昨日简报</label
            >
            <button class="accent" :disabled="saving">保存设置</button>
          </form>
        </section>
        <section>
          <h2>飞书投递</h2>
          <p>只显示最近 50 条，失败优先。更换收件人会取消原收件人的未发任务。</p>
          <div v-for="q in settings.queue" :key="q.id" class="spread row">
            <span>流水 #{{ q.event_id }} · {{ states[q.state] }} · {{ q.attempts }} 次 {{ q.result }}</span
            ><button v-if="q.state === 'failed'" :disabled="saving" @click="submit('retry', { id: q.id })">
              重试
            </button>
          </div>
        </section>
      </template>
      <template v-else-if="book">
        <template v-if="tab === '总览'">
          <article>
            <div>
              <span>人民币净流入 · {{ monthly ? '月度' : '每日' }}趋势</span><strong>{{ money(book.net) }}</strong>
              <p>已登记收款减退款和支出，按付款日汇总</p>
            </div>
            <div class="graph" :aria-label="monthly ? '每月净流入' : '每日净流入'">
              <div
                v-for="d in trend"
                :key="d.day"
                :title="d.day + ' ' + money(d.net)"
                :data-month="monthly ? d.day.slice(-2) : undefined"
                :style="{
                  height: (d.net ? Math.max(4, (Math.abs(d.net) / trendMax) * 100) : 1) + '%',
                  background: d.net < 0 ? '#ff8b67' : '#75e7c2',
                }"
              ></div>
            </div>
          </article>
          <div class="metrics">
            <section>
              <small>已登记收款</small><strong>{{ money(book.received) }}</strong>
              <p>含在线订单付款，未扣结算费用</p>
            </section>
            <section>
              <small>退款 / 其他支出</small
              ><strong>{{ money(book.refunds) }} / {{ money(book.expenses) }}</strong>
              <p>按现金发生日统计</p>
            </section>
            <section>
              <small>发放额度</small><strong>{{ num(book.issued) }}</strong>
              <p>含赠送和返利</p>
            </section>
            <section>
              <small>待核收款额度 · {{ book.unconfirmed }} 笔</small><strong>{{ num(book.pending) }}</strong
              ><button @click="filter('pending')">去核对 →</button>
            </section>
          </div>
          <div class="warn">
            待核额度仅统计可核对的用户兑换和明确现金加款。未核兑换码面额参考 <b>{{ money(book.estimated) }}</b
            >，不等同于已收现金。<details v-if="book.legacy_unclassified_count" class="legacy-note">
              <summary>另有 {{ book.legacy_unclassified_count }} 笔历史额度未分类，不计入待收款</summary>
              <p>共 {{ num(book.legacy_unclassified) }} 额度，含管理员账户旧额度及没有可核实现金凭据的历史调额/兑换记录。需要时可在账本逐笔查看，不作为应收现金。</p>
            </details>管理员加款按实际渠道和凭据单独核对。<span v-if="book.refund_unknown"
              >另有 {{ book.refund_unknown }} 笔退款缺实付数据。</span
            >
          </div>
          <section>
            <div class="spread">
              <h2>人民币收支</h2>
              <button @click="filter('', 'paid')">查看收付明细 →</button>
            </div>
            <p v-if="!cashSources.length">所选期间暂无已登记收支</p>
            <div class="metrics">
              <button v-for="source in cashSources" :key="source.kind" class="source"
                @click="filter(source.kind, 'paid')">
                <small>{{ kinds[source.kind] }} · {{ source.n }} 笔 ›</small>
                <strong>{{ money(source.cash) }}</strong>
              </button>
            </div>
          </section>
          <section>
            <h2>月度总账</h2>
            <p>按付款日汇总人民币收支，额度按发放日统计。点击月份查看收付明细。净流入未扣未登记的成本。</p>
            <p v-if="book.first_event && start < book.first_event">最早流水为 {{ book.first_event }}，此前无记录。</p>
            <div class="months">
              <div class="month headings" aria-hidden="true">
                <span>月份</span><span>兑换码</span><span>在线充值</span><span>总收款</span>
                <span>退款及支出</span><span>净流入</span><span>发放额度</span>
              </div>
              <button v-for="m in book.monthly" :key="m.month" class="month"
                :title="m.first_day + ' 至 ' + m.last_day" @click="filter('', 'paid', m)">
                <b>{{ m.month }} ›</b>
                <template v-if="m.events || m.payments">
                  <span data-label="兑换码">{{ money(m.redeemed) }}</span>
                  <span data-label="在线充值">{{ money(m.online) }}</span>
                  <span data-label="总收款">{{ money(m.received) }}</span>
                  <span data-label="退款及支出">{{ money(m.outgoing) }}</span>
                  <span data-label="净流入" :class="m.net < 0 ? 'negative' : 'positive'">{{ money(m.net) }}</span>
                  <span data-label="发放额度">{{ num(m.issued) }}</span>
                </template>
                <small v-else>暂无流水</small>
              </button>
            </div>
          </section>
          <section>
            <h2>额度与支出来源</h2>
            <p v-if="!book.groups.length">期间暂无流水</p>
            <button v-for="g in book.groups" :key="g.kind" class="spread row group" @click="filter(g.kind)">
              <span>{{ kinds[g.kind] }} · {{ g.n }} 笔</span
              ><span class="meter"
                ><i
                  :style="{
                    width: Math.max(0, Math.min(100, (g.credits / Math.max(1, book.issued)) * 100)) + '%',
                  }"
                ></i></span
              ><b
                >{{ num(g.credits) }} <small v-if="g.bonus">含赠送 {{ num(g.bonus) }}</small> ›</b
              >
            </button>
            <p v-for="f in book.foreign" :key="f.currency">
              {{ f.currency }} 净流入 {{ num(f.amount) }}（未折算人民币）
            </p>
          </section>
        </template>
        <section v-if="tab === '账本'">
          <div class="spread">
            <h2>总账明细</h2>
            <div class="tools">
              <button :aria-pressed="basis === 'occurred'" @click="changeBasis('occurred')">按发生日</button>
              <button :aria-pressed="basis === 'paid'" @click="changeBasis('paid')">按收付日</button>
            </div>
          </div>
          <div class="tools">
            <select
              v-model="kind"
              aria-label="流水类型"
              @change="goPage(1)"
            >
              <option value="">全部来源</option>
              <option v-for="(v, k) in kinds" :key="k" :disabled="basis === 'paid' && k === 'pending'" :value="k">{{ v }}</option>
            </select>
            <input
              v-model.trim="uid"
              inputmode="numeric"
              placeholder="用户编号"
              @change="goPage(1)"
            />
            <button @click="csv">导出本页</button>
            <button :disabled="!selectedRows.length" @click="open('批量核对')">
              按面额核对 {{ selectedRows.length }} 笔
            </button>
          </div>
          <div class="tools subtotal">
            <b>筛选合计 · {{ book.total }} 笔</b>
            <span>人民币净额 {{ money(book.selected_totals.cash) }}</span>
            <span>额度变动 {{ num(book.selected_totals.credits) }}</span>
            <span v-if="book.selected_totals.pending">待核 {{ book.selected_totals.pending }} 笔</span>
          </div>
          <p v-if="basis === 'paid'">按收付时间排序，仅含登记现金的流水。人民币净额不含外币。</p>
          <p v-else>按额度发放或事件发生时间排序，可能与实际收付日不同。仅勾选已核实且同日收款的卡密。</p>
          <p v-if="!book.rows.length" class="skeleton">当前筛选下暂无流水</p>
          <div v-for="x in book.rows" :key="x.id" class="row ledger">
            <div>
              <label class="tools"
                ><input
                  v-if="x.cash_pending && x.kind === 'redeem'"
                  v-model="selected"
                  type="checkbox"
                  :value="x.id"
                /><b>{{ kinds[x.kind] }} #{{ x.id }}</b
                ><small class="badge" v-if="x.cash_pending">待核收款</small
                ><small class="badge" v-else-if="x.pending && x.historic">历史未分类</small
                ><small class="badge" v-else-if="x.pending">未分类</small
                ><small class="badge" v-else-if="x.revision">已核对</small
                ><small v-else-if="x.historic">历史</small
                ><small v-if="x.delivery">{{ states[x.delivery] }}</small></label
              >
              <p>
                {{ stamp(x.occurred) }} <span v-if="x.user_id">· 用户 #{{ x.user_id }}</span>
                <span v-if="x.actor">· 操作人 #{{ x.actor }}</span>
                <span v-if="x.ref">· 关联 #{{ x.ref }}</span> {{ channels[x.channel] || x.channel }}
              </p>
              <p v-if="x.before_balance != null && x.after_balance != null">
                余额 {{ num(x.before_balance) }} → {{ num(x.after_balance) }}
              </p>
              <p v-if="x.note || x.reason">{{ x.note }} {{ x.reason }}</p>
              <p v-if="x.paid_at">收付 {{ stamp(x.paid_at) }}</p>
            </div>
            <div>
              <b>{{ x.credits > 0 ? '+' : '' }}{{ num(x.credits) }} 额度</b>
              <p>
                {{ x.cash != null ? x.currency + ' ' + num(x.cash) : x.cash_pending ? '待核实' : '未登记现金' }}
              </p>
            </div>
            <button v-if="writeable(x)" @click="open(x.cash != null ? '更正' : '核对', x)">
              {{ x.cash != null ? '更正' : '核对' }}
            </button>
          </div>
          <div class="spread">
            <small>共 {{ book.total }} 笔 · 第 {{ page }} / {{ Math.max(1, Math.ceil(book.total / 50)) }} 页</small>
            <div class="tools">
              <button
                :disabled="page <= 1"
                @click="goPage(page-1)"
              >
                上一页</button
              ><button
                :disabled="page * 50 >= book.total"
                @click="goPage(page+1)"
              >
                下一页
              </button>
            </div>
          </div>
        </section>
        <section v-if="tab === '成本' && cost">
          <h2>普通用户余额消费</h2>
          <p v-if="partialCost && !cost.overflow" class="warn">明细未覆盖整个所选区间，仅展示现存记录的估算值，缺失成本不按零计算。</p>
          <p v-if="cost.overflow" class="warn">组合超过上限，请缩短查询区间。</p>
          <template v-else>
            <div class="metrics">
              <div>
                <small>可比消费</small><strong>{{ cost.charged == null ? '—' : num(cost.charged) }}</strong>
              </div>
              <div>
                <small>估算成本</small><strong>{{ cost.cost == null ? '—' : num(cost.cost) }}</strong>
              </div>
              <div>
                <small>估算毛利</small><strong>{{ margin == null ? '—' : money(margin) }}</strong>
              </div>
            </div>
            <p class="warn">
              未核 {{ cost.unchecked || 0 }} 次不计入比较，含按张或按次
              {{ cost.fixed || 0 }} 次站内参考。折算率按当前设置，缺失时隐藏毛利。未与上游账单及结算费对账。
            </p>
            <p>现存明细起始 {{ cost.since || '未知' }} · 按估算成本排序，最多展示 200 组</p>
            <div v-for="(r, i) in cost.rows" :key="i" class="spread row">
              <div>
                {{ r.host || '未知上游' }}
                <p>{{ r.model }} · 待核 {{ r.unchecked }}</p>
              </div>
              <b>消费 {{ num(r.charged) }} / 成本 {{ num(r.cost) }}</b>
            </div>
          </template>
        </section>
        <section v-if="tab === '消息'">
          <h2>经营提醒</h2>
          <p>展示最近 80 条待核、大额、退款与异常消息，投递状态见设置。</p>
          <div v-for="a in book.alerts" :key="a.id" class="row">
            <b>{{ kinds[a.kind] }} #{{ a.id }} {{ a.summary || num(a.credits) + ' 额度' }}</b>
            <p>
              {{ stamp(a.occurred) }} {{ a.user_id ? '· 用户 #' + a.user_id : '' }}
              {{ a.ref ? '· 关联 #' + a.ref : '' }}
            </p>
          </div>
        </section>
        <section v-if="tab === '审计'">
          <h2>财务操作</h2>
          <p>最近 100 条财务变更。管理员调额前后余额在账本中查看。</p>
          <div v-for="(a, i) in book.audit" :key="i" class="row">
            <b>管理员 #{{ a.actor }} · {{ a.action }}</b> {{ a.detail }}
            <p>{{ stamp(a.created_at) }}</p>
          </div>
        </section>
      </template>
      <div v-if="modal" class="veil" @click.self="modal = ''">
        <form class="dialog" role="dialog" aria-modal="true" @submit.prevent="record">
          <h2>{{ modal }} {{ entry ? '#' + entry.id : '' }}</h2>
          <label v-if="modal === '支出'"
            >支出类型<select v-model="channel">
              <option value="server">服务器</option>
              <option value="upstream">上游充值</option>
              <option value="fee">手续费</option>
              <option value="other">其他</option>
            </select></label
          >
          <div v-if="modal === '批量核对'" class="warn">
            已核实 {{ selectedRows.length }} 笔收款，按 1:1 登记
            {{ money(selectedRows.reduce((a, x) => a + x.credits, 0)) }}
          </div>
          <label v-else
            >人民币{{ modal === '支出' ? '支出' : '实收（赠送填 0）'
            }}<input v-model="amount" required inputmode="decimal" pattern="[0-9]{1,10}([.][0-9]{1,2})?"
          /></label>
          <label>实际发生日<input v-model="paid" type="date" :max="date()" required /></label>
          <label
            >核对依据<input
              v-model.trim="reason"
              required
              maxlength="160"
              placeholder="填写批次或原因，请勿输入卡密"
          /></label>
          <div class="tools">
            <button type="button" @click="modal = ''">取消</button
            ><button class="accent" :disabled="saving">确认登记</button>
          </div>
        </form>
      </div>
    </main></AppLayout
  >
</template>
<style scoped>
.fin {
  --bg: #fff;
  --line: #e1e6eb;
  --ink: #142139;
  --muted: #57677b;
  --ac: #096b5e;
  --soft: #ecf6f3;
  max-width: 1320px;
  margin: auto;
  color: var(--ink);
  font:
    14px/1.6 system-ui,
    sans-serif;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
  min-width: 0;
}
:global(.dark .fin) {
  --bg: #152033;
  --line: #314058;
  --ink: #eef3fc;
  --muted: #a9bad1;
  --ac: #7ee5c3;
  --soft: #1b383b;
}
.fin h1 {
  font-size: clamp(23px, 3vw, 30px);
  letter-spacing: -0.03em;
}
.fin h2 {
  font-size: 17px;
  margin-bottom: 8px;
}
.fin small,
.fin p {
  font-size: 13px;
  color: var(--muted);
  margin: 4px 0;
}
.fin h1,
.fin h2,
.fin strong {
  font-weight: 690;
}
.fin header small {
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.15em;
  color: var(--ac);
}
.fin nav,
.spread,
.tools {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.spread {
  justify-content: space-between;
}
.filters {
  padding: 14px;
  background: var(--bg);
  border-radius: 18px;
  border: 1px solid var(--line);
}
.fin .shortcuts button {
  min-height: 36px;
  padding: 5px 12px;
  border-radius: 20px;
}
.dates {
  padding-top: 12px;
  margin-top: 12px;
  border-top: 1px solid var(--line);
}
.dates label {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--muted);
}
.dates small {
  margin-left: auto;
}
:global(.dark .fin input[type=date]) {
  color-scheme: dark;
}
.fin .source {
  text-align: left;
  padding: 14px;
  background: var(--soft);
}
.fin .source strong {
  font-size: 22px;
}
.months .month {
  display: grid;
  width: 100%;
  grid-template-columns: 1fr repeat(6, minmax(0, 1.12fr));
  align-items: center;
  gap: 10px;
  padding: 13px 8px;
  border: 0;
  border-bottom: 1px solid var(--line);
  border-radius: 0;
  text-align: right;
}
.months .month > :first-child {
  text-align: left;
}
.months .month small {
  grid-column: 2/-1;
}
.months .headings {
  color: var(--muted);
  font-size: 13px;
}
.positive, .negative {
  font-weight: 700;
  color: var(--ac);
}
.negative {
  color: #c74424;
}
:global(.dark .fin .negative) {
  color: #ffac8e;
}
.fin .subtotal, .fin .badge {
  background: var(--soft);
  color: var(--ac);
  border-radius: 12px;
  padding: 2px 8px;
}
.fin .subtotal {
  margin: 16px 0 10px;
  padding: 12px;
  justify-content: space-between;
}
.fin button:focus-visible, .fin input:focus-visible, .fin select:focus-visible {
  outline: 2px solid var(--ac);
  outline-offset: 2px;
}
@media (max-width: 1100px) {
  .months .headings {
    display: none;
  }
  .months .month {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    text-align: left;
  }
  .months .month b {
    grid-column: 1/-1;
  }
  .months .month span::before {
    display: block;
    font-size: 12px;
    font-weight: 400;
    content: attr(data-label);
    color: var(--muted);
  }
}
.fin nav {
  margin: 18px 0 12px;
  border-bottom: 1px solid var(--line);
  gap: 3px;
}
.fin button,
.fin input:not([type='checkbox']),
.fin select {
  border: 1px solid var(--line);
  border-radius: 11px;
  min-height: 40px;
  padding: 8px 13px;
  background: var(--bg);
  color: var(--ink);
  min-width: 0;
  max-width: 100%;
  transition: 0.18s;
}
.fin button:disabled {
  opacity: 0.5;
}
.fin button:hover:not(:disabled),
.fin button[aria-pressed='true'] {
  color: var(--ac);
  background: var(--soft);
  border-color: var(--ac);
}
.fin button.accent {
  background: var(--ac);
  color: var(--bg);
  font-weight: 650;
}
.fin nav button {
  flex: 1;
  min-width: 48px;
  max-width: 96px;
  padding: 10px 0;
  background: none !important;
  border-radius: 0;
  border: 0;
  border-bottom: 3px solid transparent;
}
.fin nav button[aria-pressed='true'] {
  border-bottom-color: var(--ac);
  font-weight: 700;
}
.fin section,
.fin article,
.dialog {
  padding: clamp(14px, 2vw, 24px);
  background: var(--bg);
  margin: 15px 0;
  border-radius: 20px;
  border: 1px solid var(--line);
  min-width: 0;
}
.fin article {
  display: flex;
  justify-content: space-between;
  align-items: center;
  background: radial-gradient(ellipse at 75% -40%, #17645b, transparent 65%), #0e2032;
  color: white;
  gap: 16px;
  flex-wrap: wrap;
  padding: clamp(22px, 3vw, 36px);
}
.fin article p {
  color: #bbd2d7;
}
.fin strong {
  display: block;
  font-size: clamp(20px, 2vw, 29px);
  letter-spacing: -0.04em;
}
.fin article strong {
  font-size: clamp(34px, 4vw, 48px);
}
.graph {
  display: flex;
  align-items: flex-end;
  justify-content: flex-end;
  height: 110px;
  gap: clamp(1px, 0.24vw, 4px);
  flex: 1;
  min-width: min(100%, 240px);
}
.graph div {
  position: relative;
  flex: 1;
  max-width: 38px;
  min-width: 0;
  border-radius: 6px;
  opacity: 0.9;
}
.graph div[data-month]::after {
  content: attr(data-month);
  position: absolute;
  top: calc(100% + 3px);
  left: 50%;
  transform: translateX(-50%);
  color: #d7e7e9;
  font-size: 10px;
}
.graph div:hover {
  opacity: 1;
  outline: 1px solid white;
}
.metrics,
.grid2 {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(210px, 100%), 1fr));
  gap: 12px;
}
.metrics section {
  margin: 0;
}
.grid2 {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  margin-top: 14px;
}
.grid2 label:not(.tools),
.dialog label {
  display: grid;
  gap: 5px;
}
.fin .warn {
  padding: 12px 16px;
  border-radius: 13px;
  background: var(--soft);
  color: var(--ac);
  margin: 12px 0;
}
.fin .row {
  padding: 14px 0;
  border: 0;
  border-bottom: 1px solid var(--line);
  border-radius: 0;
}
.fin .group {
  width: 100%;
}
.meter {
  width: 35%;
  height: 7px;
  background: var(--line);
  overflow: hidden;
  border-radius: 6px;
}
.meter i {
  height: 100%;
  display: block;
  background: var(--ac);
}
.ledger {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(100px, 25%) 76px;
  gap: 10px;
  align-items: center;
}
.ledger:last-of-type {
  margin-bottom: 18px;
}
.fin .ledger + .spread {
  margin-top: 16px;
}
.veil {
  position: fixed;
  inset: 0;
  background: #06151e99;
  display: grid;
  place-items: center;
  z-index: 100;
  padding: 15px;
}
.dialog {
  width: min(440px, 100%);
  display: grid;
  gap: 14px;
  max-height: 92dvh;
  overflow: auto;
}
.masked :is(article, .metrics, section, .warn) {
  filter: blur(7px);
  user-select: none;
  pointer-events: none;
}
.skeleton {
  padding: 56px 10px;
  text-align: center;
  color: var(--muted);
}
@media (max-width: 650px) {
  .months .month {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .dates label {
    flex: 1 1 145px;
  }
  .dates small {
    margin-left: 0;
  }
  .fin .shortcuts button {
    flex: 1 1 26%;
    min-height: 44px;
    padding: 5px;
  }
  .grid2,
  .ledger {
    grid-template-columns: 1fr;
  }
  .ledger button {
    justify-self: start;
  }
  .fin .meter {
    display: none;
  }
  .fin nav {
    gap: 0;
  }
  .fin nav button {
    min-width: 0;
    font-size: 13px;
  }
  .fin .filters input {
    flex: 1 1 124px;
    padding: 7px 4px;
  }
  .graph {
    height: 78px;
  }
  .fin header .tools button {
    padding: 6px 9px;
  }
  .fin .metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .fin .metrics section {
    padding: 12px;
  }
  .fin .metrics strong {
    font-size: 18px;
  }
}
</style>
