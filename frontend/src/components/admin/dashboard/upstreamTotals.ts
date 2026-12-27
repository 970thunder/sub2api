import type { CostRow } from '@/api/admin/upstreamCosts'

// 10 price decimals + 9 declared rate decimals + 1 Hub conversion decimal. Keep the sign of even sub-cent differences
// when summing rows with different snapshots and rounding for display.
const places = 20
export function units(value: string) {
  const [whole, fraction = ''] = value.split('.')
  return BigInt(whole + fraction.padEnd(places, '0'))
}
export function amount(value: bigint) {
  const n = Number(value) / 10 ** places
  return '$' + n.toLocaleString('en-US', {
    minimumFractionDigits: 2, maximumFractionDigits: n && Math.abs(n) < 0.01 ? places : 4
  })
}

export const dimensions = ['host', 'model', 'day', 'group', 'account', 'rates'] as const
export type Dimension = typeof dimensions[number]
export function total() {
  return {
    requests: 0, tokens: 0, unchecked: 0, fallback: 0, adjusted: 0, history: 0, snapshot: 0,
    neighbor: 0, fluxFlash: 0, images: 0, calls: 0, fixed: 0,
    base: BigInt(0), original: BigInt(0), cost: BigInt(0), matched: BigInt(0),
    charged: BigInt(0), gap: BigInt(0)
  }
}
export type Total = ReturnType<typeof total>
export function add(t: Total, row: CostRow) {
  t.requests += row.requests
  t.tokens += row.tokens
  t.fallback += row.fallback
  t.unchecked += row.unchecked
  const priced = row.requests - row.unchecked
  if (row.conversion === 0.1) t.adjusted += priced
  if (row.source === 'snapshot' || row.source === 'fluxFlash') t.snapshot += priced
  if (row.source === 'fluxFlash') t.fluxFlash += priced
  if (row.source === 'history') t.history += priced
  if (row.source === 'neighbor') t.neighbor += priced
  if (row.kind === 'image') t.images += row.quantity
  if (row.kind === 'search' || row.kind === 'request') t.calls += row.quantity
  if (row.source === 'groupPrice' || row.source === 'accountPrice' || row.source === 'recordPrice') t.fixed += priced
  t.base += units(row.base)
  t.original += units(row.original)
  t.cost += units(row.cost)
  t.matched += units(row.matched)
  t.charged += units(row.charged)
  t.gap = t.matched - t.cost
}

export function groupCosts(rows: CostRow[], dimension: Dimension, wallet: boolean) {
  const summary = total()
  const buckets = new Map<string, { key: string; first: CostRow; stats: Total }>()
  for (const row of rows) {
    const key = JSON.stringify({
      host: row.host, day: row.day, model: row.model, account: row.account_id, group: row.group_id,
      rates: [row.host, row.account_id, row.group_id, row.requested, row.model, row.user_rate, row.rate, row.declared_rate, row.conversion, row.source, row.kind, row.tier, row.unit_price, row.group_price]
    }[dimension])
    let bucket = buckets.get(key)
    if (!bucket) {
      bucket = { key, first: row, stats: total() }
      buckets.set(key, bucket)
    }
    add(bucket.stats, row)
    add(summary, row)
  }
  const groups = Array.from(buckets.values()).sort((a, b) => {
    if (dimension === 'day') return b.first.day.localeCompare(a.first.day)
    if (wallet && a.stats.gap !== b.stats.gap) return a.stats.gap < b.stats.gap ? -1 : 1
    return Number(b.stats.cost - a.stats.cost) || a.key.localeCompare(b.key)
  })
  return { summary, groups }
}
