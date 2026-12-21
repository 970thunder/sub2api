import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import type { CostRow } from '@/api/admin/upstreamCosts'
import UpstreamCostsPanel from '../UpstreamCostsPanel.vue'
import { groupCosts, units } from '../upstreamTotals'

const get = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin/upstreamCosts', () => ({ getUpstreamCosts: get }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (s: string) => s.split('.').pop() }) }))
const base: CostRow = {
  day: '2025-12-31', host: 'hubway.cc', account_id: 2, account_name: 'Hub A',
  group_id: 7, group_name: 'Group A', scope: 'wallet', model: 'Model-A', requested: 'Alias',
  requests: 1, tokens: 50, unchecked: 0, fallback: 0, rate: 10, user_rate: 0.08, factor: 0.1, declared_rate: 1, conversion: 0.1, source: 'snapshot',
  charged: '0.8', matched: '0.8', base: '10', original: '100', cost: '1'
}
const response = {
  as_of: '2026-01-01', since: '2025-12-01', overflow: false,
  rows: [base, { ...base, scope: 'admin', cost: '300' },
    { ...base, host: 'b.test', conversion: 1, factor: 1, source: 'history', charged: '4', matched: '4', cost: '1' }]
}
beforeEach(() => get.mockReset().mockResolvedValue(response))

it('uses decimal amounts, excludes unmatched charges and groups by snapshot', () => {
  const rows = [
    { ...base, matched: '0.1', cost: '0.30000000000001' },
    { ...base, matched: '0.2', cost: '0', rate: 1 },
    { ...base, matched: '0', cost: '0', charged: '100', unchecked: 1, rate: 1 }
  ]
  const { groups, summary } = groupCosts(rows, 'rates', true)
  expect(groups).toHaveLength(2)
  expect(summary.gap).toBe(units('-0.00000000000001'))
  expect(summary.unchecked).toBe(1)
  expect(summary.adjusted).toBe(2)
  expect(summary.tokens).toBe(150)
})
it('shows worst spread first and drills down locally without applying the rate twice', async () => {
  const w = mount(UpstreamCostsPanel)
  await flushPromises()
  expect(w.text()).toContain('historyNote')
  expect(w.text()).toContain('snapshotNote')
  expect(w.get('tbody tr').text()).toContain('hubway.cc')
  expect(w.get('tbody tr').text()).toContain('$-0.20')
  expect(w.get('tbody tr').text()).toContain('1.250×')
  await w.get('button.link').trigger('click')
  expect(w.get('tbody').text()).toContain('Model-A')
  await w.get('button.link').trigger('click')
  expect(w.get('tbody').text()).toContain('Alias → Model-A')
  expect(w.get('tbody').text()).toContain('Hub A #2')
  expect(w.get('tbody').text()).toContain('Group A #7')
  expect(w.get('tbody').text()).toContain('equation')
  await w.get('select[aria-label="scope"]').setValue('admin')
  expect(w.text()).toContain('$300.00')
  expect(w.text()).not.toContain('margin')
  expect(get).toHaveBeenCalledTimes(1)
  w.unmount()
})
it('does not claim a zero margin for free or unknown pricing', async () => {
  get.mockResolvedValueOnce({ ...response, rows: [{ ...base, charged: '0', matched: '0' }] })
  const w = mount(UpstreamCostsPanel)
  await flushPromises()
  expect(w.text()).toContain('$-1.00')
  expect(w.text()).not.toContain('Infinity')
  expect(w.text()).not.toContain('%')
  get.mockResolvedValueOnce({ ...response, rows: [{ ...base, cost: '0', matched: '0', unchecked: 1 }] })
  await w.get('header button').trigger('click')
  await flushPromises()
  expect(w.text()).toContain('unchecked')
  expect(w.get('tbody td[data-title="gap"]').text()).toBe('—')
  w.unmount()
})
it('discards stale results and handles a failed retry, invalid range and overflow', async () => {
  let finish!: (data: unknown) => void
  get.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
  const w = mount(UpstreamCostsPanel)
  get.mockRejectedValueOnce(new Error('network'))
  await w.get('select[aria-label="range"]').setValue('week')
  finish(response)
  await flushPromises()
  expect(w.text()).toContain('retry')
  expect(w.find('table').exists()).toBe(false)
  get.mockResolvedValueOnce({ ...response, overflow: true })
  await w.get('[role="alert"] button').trigger('click')
  await flushPromises()
  expect(w.text()).toContain('overflow')
  await w.get('select[aria-label="range"]').setValue('custom')
  await w.get('input[aria-label="from"]').setValue('2001-01-01')
  await w.findAll('button').find(b => b.text() === 'apply')!.trigger('click')
  expect(w.text()).toContain('invalid')
  expect(get).toHaveBeenCalledTimes(3)
  w.unmount()
})

it('can isolate requests with account pricing without a second query', async () => {
  get.mockResolvedValueOnce({ ...response, rows: [base, { ...base, host: 'fallback.test', fallback: 1 }] })
  const w = mount(UpstreamCostsPanel)
  await flushPromises()
  expect(w.text()).toContain('fallback.test')
  await w.get('input[type="checkbox"]').setValue(true)
  expect(w.get('tbody').text()).not.toContain('fallback.test')
  expect(w.text()).toContain('hubway.cc')
  expect(get).toHaveBeenCalledTimes(1)
  w.unmount()
})

it('separates historical and captured rates and preserves the smallest Hub amount', () => {
  const { groups, summary } = groupCosts([
    { ...base, cost: '0.00000000000000000001' },
    { ...base, source: 'history', cost: '0.01' },
    { ...base, source: 'unavailable', unchecked: 1, factor: null, declared_rate: null, cost: '0', matched: '0' }
  ], 'rates', true)
  expect(groups).toHaveLength(3)
  expect(summary.cost).toBe(units('0.01') + BigInt(1))
  expect(summary.history).toBe(1)
  expect(summary.snapshot).toBe(1)
  expect(summary.adjusted).toBe(2)
  expect(summary.unchecked).toBe(1)
})
