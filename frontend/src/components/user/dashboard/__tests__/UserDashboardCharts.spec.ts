import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import UserDashboardCharts from '../UserDashboardCharts.vue'
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const usage = {
  requests: 23,
  input_tokens: 9,
  output_tokens: 1,
  cache_creation_tokens: 1,
  cache_read_tokens: 5,
  total_tokens: 16,
  cost: 2,
  actual_cost: 0.18
}
function renderCharts() {
  return mount(UserDashboardCharts, {
    props: {
      startDate: '2026-12-01',
      endDate: '2026-12-02',
      granularity: 'day',
      loading: false,
      trend: [{ ...usage, date: '2026-12-01' }],
      models: [
        { ...usage, model: 'Model A' },
        { ...usage, model: 'Model B', total_tokens: 0 }
      ]
    },
    global: { stubs: { DateRangePicker: true, Select: true, LoadingSpinner: true } }
  })
}
describe('Dashboard chart data', () => {
  it('uses the actual charge, shows token totals and handles a single point', async () => {
    const w = renderCharts()
    expect(w.get('.hy-tip').text()).toBe('16')
    expect(w.get('.hy-center b').text()).toBe('16')
    expect(w.findAll('.hy-pie circle')).toHaveLength(1)
    expect(w.get('.hy-anim').attributes('d')).not.toContain('NaN')
    await w.findAll('.hy-pills button')[1].trigger('click')
    expect(w.get('.hy-tip').text()).toBe('23')
    await w.findAll('.hy-pills button')[2].trigger('click')
    expect(w.get('.hy-tip').text()).toBe('$0.18')
    await w.get('.hy-refresh').trigger('click')
    expect(w.emitted('refresh')).toHaveLength(1)
  })
  it('does not manufacture trend points or model shares while loading or empty', async () => {
    const w = renderCharts()
    await w.setProps({ trend: [], models: [], loading: true })
    expect(w.findAll('.hy-chart-loading')).toHaveLength(2)
    await w.setProps({ loading: false })
    expect(w.find('.hy-anim').exists()).toBe(false)
    expect(w.get('.hy-center b').text()).toBe('0')
    expect(w.find('.hy-legend').exists()).toBe(false)
  })
})
