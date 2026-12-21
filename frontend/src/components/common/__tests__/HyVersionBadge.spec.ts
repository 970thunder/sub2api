import { enableAutoUnmount, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import HyVersionBadge from '../HyVersionBadge.vue'

const { auth, app } = vi.hoisted(() => ({
  auth: { isAdmin: true },
  app: {
    currentVersion: '0.2.31-hy.1', latestVersion: '0.2.32', hasUpdate: true,
    versionLoading: false, versionWarning: false, fetchVersion: vi.fn()
  }
}))
vi.mock('@/stores', () => ({ useAuthStore: () => auth, useAppStore: () => app }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.clearAllMocks()
  auth.isAdmin = true
  app.versionWarning = false
  app.hasUpdate = true
})
describe('HyModel version menu', () => {
  it('only checks upstream and links to release notes', async () => {
    const w = mount(HyVersionBadge)
    expect(app.fetchVersion).toHaveBeenCalledWith(false)
    await w.get('button').trigger('click')
    expect(w.text()).toContain('v0.2.31-hy.1')
    expect(w.text()).toContain('version.hyProtected')
    expect(w.text()).toContain('version.hyPending')
    expect(w.get('a').attributes('href')).toBe('https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.32')
    expect(w.findAll('section button')).toHaveLength(1)
    await w.get('section button').trigger('click')
    expect(app.fetchVersion).toHaveBeenCalledWith(true)
    w.get('section button').element.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await w.vm.$nextTick()
    expect(w.get('button').attributes('aria-expanded')).toBe('false')
    await vi.waitFor(() => expect(w.find('section').exists()).toBe(false))
  })
  it('does not present failed checks as current', async () => {
    app.versionWarning = true
    app.hasUpdate = false
    const w = mount(HyVersionBadge)
    await w.get('button').trigger('click')
    expect(w.text()).toContain('version.hyUnavailable')
    expect(w.text()).not.toContain('version.hySynced')
  })
  it('does not load admin data for users', () => {
    auth.isAdmin = false
    const w = mount(HyVersionBadge, { props: { version: 'v0.2.31-hy.1' } })
    expect(w.text()).toBe('v0.2.31-hy.1')
    expect(w.find('button').exists()).toBe(false)
    expect(app.fetchVersion).not.toHaveBeenCalled()
  })
})
