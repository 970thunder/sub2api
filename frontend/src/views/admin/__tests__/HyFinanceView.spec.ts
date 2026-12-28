import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import HyFinanceView from '../HyFinanceView.vue'

const get = vi.hoisted(() => vi.fn())
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<slot />' } }))
vi.mock('@/api/client', () => ({ apiClient: { get } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({}) }))

const book = {
  net: 310, received: 320, refunds: 10, expenses: 0, issued: 300, pending: 0,
  estimated: 0, unconfirmed: 0, legacy_unclassified: 0, legacy_unclassified_count: 0, series: [], groups: [], foreign: [], total: 51,
  rows: [], rates: { credit: 1, cost: 1 }, cashflow: [{ kind: 'redeem', n: 51, cash: 320, currency: 'CNY' }],
  selected_totals: { cash: 320, credits: 300, pending: 0 },
  monthly: [{ month: '2024-02', first_day: '2024-02-01', last_day: '2024-02-29',
    net: 310, payments: 51, received: 320, redeemed: 320, online: 0, outgoing: 10, issued: 300 }],
}
const render = async () => {
  const wrapper = mount(HyFinanceView)
  await flushPromises()
  return wrapper
}

describe('HyFinanceView', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2024-12-31T16:05:00Z'))
    get.mockReset().mockResolvedValue({ data: book })
  })
  afterEach(() => vi.useRealTimers())

  it('uses Beijing year boundaries, drills into leap February and preserves the filter across pages', async () => {
    const wrapper = await render()
    const params = () => get.mock.calls.at(-1)?.[1].params
    expect(params()).toMatchObject({ start_date: '2025-01-01', end_date: '2025-01-01' })
    await wrapper.findAll('button').find(b => b.text() === '去年')!.trigger('click')
    await flushPromises()
    expect(params()).toMatchObject({ start_date: '2024-01-01', end_date: '2024-12-31' })
    expect(wrapper.text()).toContain('366 天')
    expect(wrapper.get('.graph div').attributes('style')).toContain('height: 100%')
    await wrapper.get('button.month').trigger('click')
    await flushPromises()
    expect(params()).toMatchObject({ basis: 'paid', start_date: '2024-02-01', end_date: '2024-02-29' })
    await wrapper.findAll('button').find(b => b.text() === '下一页')!.trigger('click')
    await flushPromises()
    expect(params()).toMatchObject({ basis: 'paid', page: 2 })
    expect(wrapper.get('.subtotal').text()).toContain('¥320.00')
  })

  it('submits both dates together, rejects excess days and distinguishes access errors', async () => {
    const wrapper = await render()
    await wrapper.get('[aria-label="开始日期"]').setValue('2024-01-01')
    expect(wrapper.text()).toContain('最多查看 366 天')
    await wrapper.get('form.filters').trigger('submit')
    expect(get).toHaveBeenCalledTimes(1)
    await wrapper.get('[aria-label="结束日期"]').setValue('2024-12-31')
    expect(get).toHaveBeenCalledTimes(1)
    get.mockRejectedValueOnce({ status: 403 })
    await wrapper.get('form.filters').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('管理员登录')
  })

  it('keeps unclassified legacy credits separate from cash awaiting review', async () => {
    get.mockResolvedValueOnce({ data: {
      ...book, pending: 0, unconfirmed: 0, estimated: 0,
      legacy_unclassified: 103695.93, legacy_unclassified_count: 103,
    } })
    const wrapper = await render()
    expect(wrapper.text()).toContain('待核收款额度 · 0 笔')
    expect(wrapper.text()).toContain('103 笔历史额度未分类，不计入待收款')
    expect(wrapper.find('details').element.open).toBe(false)
    expect(wrapper.text()).toContain('103,695.93')
  })

  it('does not offer confirmation for historic unclassified credits', async () => {
    get.mockImplementation(() => Promise.resolve({ data: {
      ...book,
      rows: [{
        id: 7, kind: 'redeem', occurred: '2026-04-09T00:00:00Z', credits: 10,
        before_balance: 0, after_balance: 10, cash: null, bonus: 0, currency: 'CNY', paid_at: null,
        channel: '', historic: true, revision: 0, pending: true, cash_pending: false,
      }],
    } }))
    const wrapper = await render()
    await wrapper.findAll('button').find(button => button.text() === '账本')!.trigger('click')
    await flushPromises()
    expect(wrapper.get('.ledger').text()).toContain('历史未分类')
    expect(wrapper.get('.ledger').findAll('button')).toHaveLength(0)
  })

  it('never shows a full period margin for incomplete cost history', async () => {
    const wrapper = await render()
    await wrapper.findAll('button').find(b => b.text() === '去年')!.trigger('click')
    await flushPromises()
    get.mockResolvedValueOnce({ data: book }).mockResolvedValueOnce({
      data: { since: '2024-09-01', charged: 80, cost: 30, rows: [] },
    })
    await wrapper.findAll('button').find(b => b.text() === '成本')!.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('明细未覆盖')
    expect(wrapper.text()).not.toContain('¥50.00')
  })
})
