import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import OpsTTFTRoutes from '../OpsTTFTRoutes.vue'

const fetchStats = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin/ops', () => ({ opsAPI: { getOpenAITokenStats: fetchStats } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('OpsTTFTRoutes', () => {
  it('only loads when expanded and ignores a late response from the previous group', async () => {
    let finish!: (value: unknown) => void
    fetchStats.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = mount(OpsTTFTRoutes, { props: { platform: 'openai', groupId: 10 } })
    expect(fetchStats).not.toHaveBeenCalled()
    await wrapper.get('button').trigger('click')
    expect(fetchStats).toHaveBeenCalledWith(
      { time_range: '1h', group_id: 10, platform: 'openai', breakdown: 'account' },
      expect.any(Object)
    )
    fetchStats.mockResolvedValueOnce({ routes: [{
      group_id: 46, group_name: '标准组', account_id: 3, account_name: '线路 A',
      model: 'test', samples: 10, slow: 2, p50_ms: 1234, p95_ms: 31500
    }] })
    await wrapper.setProps({ groupId: 46 })
    await flushPromises()
    finish({ routes: [] })
    await flushPromises()
    const [group, account] = wrapper.findAll('tbody td')
    expect(group.get('div').text()).toBe('标准组')
    expect(group.get('span').text()).toBe('#46')
    expect(account.get('div').text()).toBe('线路 A')
    expect(account.get('span').text()).toBe('#3')
    expect(wrapper.text()).toContain('31.50')
    expect(wrapper.text()).toContain('20.0%')
    await wrapper.get('button').trigger('click')
    await wrapper.setProps({ groupId: null })
    expect(fetchStats).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('keeps duplicate names identifiable and exposes full long names', async () => {
    const name = '上游节点'.repeat(12)
    fetchStats.mockResolvedValueOnce({ routes: [3, 4].map(id => ({
      group_id: id, group_name: '标准组', account_id: id + 10, account_name: name,
      samples: 1, slow: 0, p50_ms: 100, p95_ms: 100
    })) })
    const wrapper = mount(OpsTTFTRoutes, { props: { platform: '', groupId: null } })
    await wrapper.get('button').trigger('click')
    await flushPromises()
    const rows = wrapper.findAll('tbody tr')
    expect(rows).toHaveLength(2)
    rows.forEach((row, i) => {
      const [group, account] = row.findAll('td')
      expect(group.get('span').text()).toBe('#' + (i + 3))
      expect(account.get('span').text()).toBe('#' + (i + 13))
      expect(account.get('div').attributes('title')).toBe(name)
    })
    wrapper.unmount()
  })

  it('distinguishes ungrouped rows from unavailable names and older responses', async () => {
    const metrics = { samples: 1, slow: 0, p50_ms: 100, p95_ms: 100 }
    fetchStats.mockResolvedValueOnce({ routes: [
      { ...metrics, group_id: null, account_id: 3, account_name: '   ' },
      { ...metrics, group_id: 46, account_id: 4 }
    ] })
    const wrapper = mount(OpsTTFTRoutes, { props: { platform: '', groupId: null } })
    await wrapper.get('button').trigger('click')
    await flushPromises()
    const [first, second] = wrapper.findAll('tbody tr')
    expect(first.get('td').text()).toBe('admin.ops.ttftRoutes.ungrouped')
    expect(first.text()).toContain('ttftRoutes.unknownAccount')
    expect(first.text()).toContain('#3')
    expect(second.text()).toContain('ttftRoutes.unknownGroup')
    expect(second.text()).toContain('#46')
    expect(second.text()).toContain('ttftRoutes.unknownAccount')
    expect(second.text()).toContain('#4')
    wrapper.unmount()
  })

  it('distinguishes an error from a successful empty response', async () => {
    fetchStats.mockRejectedValueOnce(new Error()).mockResolvedValueOnce({})
    const wrapper = mount(OpsTTFTRoutes, { props: { platform: '', groupId: null } })
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('ttftRoutes.error')
    await wrapper.findAll('button')[3].trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('ttftRoutes.empty')
    expect(fetchStats.mock.calls.at(-1)?.[0].time_range).toBe('1d')
    wrapper.unmount()
  })
})
