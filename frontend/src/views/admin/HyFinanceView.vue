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
  delivery?: string
}
interface Book {
  received: number
  net: number
  expenses: number
  refunds: number
  issued: number
  estimated: number
  pending: number
  unconfirmed: number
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
  devices: { id: number; label: string; expires_at: string }[]
  queue: { id: number; event_id: number; state: string; attempts: number; result: string }[]
}
const app = useAppStore(),
  root = '/admin/finance/'
const kinds: Record<string, string> = {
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
const start = ref(date(6)),
  end = ref(date()),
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
  label = ref(''),
  secret = ref(''),
  token = ref(''),
  requestID = ref('')
const trendMax = computed(() => Math.max(1, ...(book.value?.series || []).map((d) => Math.abs(d.net))))
const margin = computed(() => {
  const r = book.value?.rates,
    c = cost.value
  return c && !c.overflow && c.charged != null && r?.credit && r?.cost
    ? c.charged * r.credit - c.cost * r.cost
    : null
})
const selectedRows = computed(
  () =>
    book.value?.rows.filter((x) => selected.value.includes(x.id) && x.kind === 'redeem' && x.pending) || [],
)
const writeable = (r: EventRow) => r.pending || r.revision > 0 || (r.kind === 'admin' && r.credits > 0)
let seq = 0
function range(n: number) {
  start.value = date(n - 1)
  end.value = date()
  page.value = 1
  void load()
}
function filter(k: string) {
  kind.value = k
  page.value = 1
  tab.value = '账本'
  void load()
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
    page: page.value,
    kind: kind.value,
    user: uid.value || '0',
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
  } catch {
    if (seq === i) error.value = '读取失败。请确认管理员登录有效，所选范围不超过 31 天，再重试。'
  } finally {
    if (seq === i) busy.value = false
  }
}
watch(tab, () => {
  token.value = ''
  secret.value = ''
  void load()
})
onMounted(load)
function open(op: string, r?: EventRow) {
  entry.value = r
  amount.value = r?.kind === 'redeem' ? String(r.cash ?? r.credits) : String(r?.cash ?? '')
  paid.value = date()
  reason.value = ''
  modal.value = op
  requestID.value = crypto.randomUUID()
}
async function submit(op: string, payload: object) {
  if (saving.value) return
  saving.value = true
  try {
    const { data } = await apiClient.post<{ token?: string }>(root + op, payload)
    token.value = data.token || ''
    secret.value = ''
    modal.value = ''
    label.value = ''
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
      <div v-if="tab !== '设置'" class="tools filters">
        <button
          v-for="n in [1, 7, 30]"
          :key="n"
          :aria-pressed="start === date(n - 1) && end === date()"
          @click="range(n)"
        >
          {{ n === 1 ? '今日' : '近 ' + n + ' 天' }}
        </button>
        <input
          v-model="start"
          type="date"
          aria-label="开始日期"
          :max="end"
          @change="
            page = 1
            load()
          "
        /><input
          v-model="end"
          type="date"
          aria-label="结束日期"
          :max="date()"
          @change="
            page = 1
            load()
          "
        /><small>北京时间</small>
      </div>
      <p v-if="error" role="alert" class="warn">{{ error }} <button @click="load">重试</button></p>
      <div v-else-if="busy" role="status" class="skeleton">正在核对数据…</div>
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
          <h2>安卓只读设备</h2>
          <p>有效期 30 天。仅在受信任的设备上输入授权码。撤销后该设备将无法刷新数据。</p>
          <form class="tools" @submit.prevent="submit('device', { label })">
            <input v-model.trim="label" placeholder="设备名称" maxlength="50" required /><button
              :disabled="saving"
            >
              生成设备授权码
            </button>
          </form>
          <div v-if="token" class="warn">
            <p>仅显示一次，请勿转发</p>
            <code>{{ token }}</code
            ><button @click="token = ''">隐藏</button>
          </div>
          <div v-for="d in settings.devices" :key="d.id" class="spread row">
            <span>{{ d.label }} · {{ stamp(d.expires_at) }} 到期</span
            ><button :disabled="saving" @click="submit('revoke', { id: d.id })">撤销</button>
          </div>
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
              <span>人民币净流入</span><strong>{{ money(book.net) }}</strong>
              <p>已登记收款减退款和支出，按付款日汇总</p>
            </div>
            <div class="graph" aria-label="每日净流入">
              <div
                v-for="d in book.series"
                :key="d.day"
                :title="d.day + ' ' + money(d.net)"
                :style="{
                  height: Math.max(4, (Math.abs(d.net) / trendMax) * 100) + '%',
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
              <small>待核额度 · {{ book.unconfirmed }} 笔</small><strong>{{ num(book.pending) }}</strong
              ><button @click="filter('pending')">去核对 →</button>
            </section>
          </div>
          <div class="warn">
            未核兑换码按 1:1 参考 <b>{{ money(book.estimated) }}</b
            >，确认实收后计入现金。管理员加款单独核对。<span v-if="book.refund_unknown"
              >另有 {{ book.refund_unknown }} 笔退款缺实付数据。</span
            >
          </div>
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
          <div class="tools">
            <select
              v-model="kind"
              aria-label="流水类型"
              @change="
                page = 1
                load()
              "
            >
              <option value="">全部来源</option>
              <option v-for="(v, k) in kinds" :key="k" :value="k">{{ v }}</option>
            </select>
            <input
              v-model.trim="uid"
              inputmode="numeric"
              placeholder="用户编号"
              @change="
                page = 1
                load()
              "
            />
            <button @click="csv">导出本页</button>
            <button :disabled="!selectedRows.length" @click="open('批量核对')">
              按面额核对 {{ selectedRows.length }} 笔
            </button>
          </div>
          <p>勾选已在卡密平台核对的兑换，逐笔核对支持修改实际收款日与金额。日期筛选按发放或登记时间。</p>
          <div v-for="x in book.rows" :key="x.id" class="row ledger">
            <div>
              <label class="tools"
                ><input
                  v-if="x.pending && x.kind === 'redeem'"
                  v-model="selected"
                  type="checkbox"
                  :value="x.id"
                /><b>{{ kinds[x.kind] }} #{{ x.id }}</b
                ><small v-if="x.historic">历史</small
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
              <p v-if="x.paid_at">付款 {{ stamp(x.paid_at) }}</p>
            </div>
            <div>
              <b>{{ x.credits > 0 ? '+' : '' }}{{ num(x.credits) }} 额度</b>
              <p>
                {{ x.cash != null ? x.currency + ' ' + num(x.cash) : x.pending ? '待核实' : '未登记现金' }}
              </p>
            </div>
            <button v-if="writeable(x)" @click="open(x.cash != null ? '更正' : '核对', x)">
              {{ x.cash != null ? '更正' : '核对' }}
            </button>
          </div>
          <div class="spread">
            <small>共 {{ book.total }} 笔 · 第 {{ page }} 页</small>
            <div class="tools">
              <button
                :disabled="page <= 1"
                @click="
                  page--
                  load()
                "
              >
                上一页</button
              ><button
                :disabled="page * 50 >= book.total"
                @click="
                  page++
                  load()
                "
              >
                下一页
              </button>
            </div>
          </div>
        </section>
        <section v-if="tab === '成本' && cost">
          <h2>普通用户余额消费</h2>
          <p v-if="cost.overflow" class="warn">组合超过上限，请缩短查询区间。</p>
          <template v-else>
            <div class="metrics">
              <div>
                <small>可比消费</small><strong>{{ num(cost.charged) }}</strong>
              </div>
              <div>
                <small>估算成本</small><strong>{{ num(cost.cost) }}</strong>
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
  gap: 4px;
  height: 110px;
  flex: 1;
  min-width: min(100%, 240px);
}
.graph div {
  flex: 1;
  max-width: 38px;
  border-radius: 6px;
  opacity: 0.9;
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
