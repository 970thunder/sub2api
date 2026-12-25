import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import AppLayout from '../AppLayout.vue'
import AppSidebar from '../AppSidebar.vue'
import AppHeader from '../AppHeader.vue'

const route = reactive({ name: 'Dashboard', meta: { requiresAdmin: false } })
const app = reactive({ sidebarCollapsed: false })
const auth = reactive({ isAdmin: false })
vi.mock('vue-router', () => ({ useRoute: () => route }))
vi.mock('@/stores', () => ({ useAppStore: () => app }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/stores/onboarding', () => ({ useOnboardingStore: () => ({ setReplayCallback: vi.fn() }) }))
vi.mock('@/composables/useOnboardingTour', () => ({ useOnboardingTour: () => ({ replayTour: vi.fn() }) }))
vi.mock('../AppSidebar.vue', () => ({
  default: { name: 'AppSidebar', props: ['consoleTheme'], template: '<aside />' }
}))
vi.mock('../AppHeader.vue', () => ({
  default: { name: 'AppHeader', props: ['consoleTheme', 'showPageHeading'], template: '<header />' }
}))

enableAutoUnmount(afterEach)
beforeEach(() => {
  auth.isAdmin = false
  app.sidebarCollapsed = false
  route.name = 'Dashboard'
  route.meta.requiresAdmin = false
})

describe('user console appearance', () => {
  it.each(['Dashboard', 'Keys', 'Usage', 'PurchaseSubscription', 'Profile', 'CustomPage', 'NewUserPage'])(
    'mounts the shared sky and navigation directly on %s',
    (name) => {
      route.name = name
      const view = mount(AppLayout)
      expect(view.classes()).toContain('user-shell-console')
      expect(view.find('.hy-sky').exists()).toBe(true)
      expect(view.find('.user-shell-aura').exists()).toBe(false)
      expect(view.getComponent(AppSidebar).props('consoleTheme')).toBe(true)
      expect(view.getComponent(AppHeader).props('consoleTheme')).toBe(true)
      expect(view.getComponent(AppHeader).props('showPageHeading')).toBe(name !== 'Dashboard')
    }
  )

  it('keeps the same sidebar width when leaving the dashboard, including when collapsed', async () => {
    const view = mount(AppLayout)
    expect(view.attributes('style')).toContain('215px')
    app.sidebarCollapsed = true
    route.name = 'Keys'
    await nextTick()
    expect(view.attributes('style')).toContain('72px')
    expect(view.getComponent(AppSidebar).props('consoleTheme')).toBe(true)
    expect(view.getComponent(AppHeader).props('showPageHeading')).toBe(true)
  })

  it('leaves the administrator workspace alone', () => {
    auth.isAdmin = true
    route.name = 'AdminDashboard'
    route.meta.requiresAdmin = true
    const view = mount(AppLayout)
    expect(view.find('.hy-sky').exists()).toBe(false)
    expect(view.find('.user-shell-aura').exists()).toBe(true)
    expect(view.getComponent(AppHeader).props('consoleTheme')).toBe(false)
    expect(view.getComponent(AppSidebar).props('consoleTheme')).toBe(false)
  })
})
