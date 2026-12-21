import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'

import HomeView from '../HomeView.vue'

const { appStore, authStore } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Fallback site',
    siteLogo: '',
    docUrl: '',
    backendModeEnabled: false,
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isAdmin: false,
    user: null as { email?: string } | null,
    checkAuth: vi.fn(),
  },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

function mountHome(settings: Record<string, unknown> = {}) {
  appStore.cachedPublicSettings = {
    site_name: 'Test site',
    site_subtitle: 'Test subtitle',
    ...settings,
  }

  return mount(HomeView, {
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: { template: '<span data-testid="icon" />' },
      },
    },
  })
}

function compactDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper.get('[data-testid="compact-home"]').findComponent(RouterLinkStub).props('to')
}

function modelPlazaDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper
    .findAllComponents(RouterLinkStub)
    .find((link) => link.props('to') === '/model-plaza')
    ?.props('to')
}

describe('HomeView compact mode', () => {
  beforeEach(() => {
    appStore.backendModeEnabled = false
    authStore.isAuthenticated = false
    authStore.isAdmin = false
    authStore.user = null
    authStore.checkAuth.mockClear()
    appStore.fetchPublicSettings.mockClear()
    localStorage.clear()
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
  })

  it.each(['Sub2API', '  sub2api ', '', 'HyModel'])('renders the HyModel brand for "%s"', (site_name) => {
    const wrapper = mountHome({ site_name, site_subtitle: 'Subscription to API Conversion Platform' })
    expect(wrapper.get('.home-brand').text()).toBe('HyModel')
    expect(wrapper.get('h1').text()).toBe('HyModel')
    expect(wrapper.find('.home-hero__overline').exists()).toBe(false)
    expect(wrapper.get('.home-footer__brand').text()).toBe('HyModel')
    expect(wrapper.find('.hy-prism').exists()).toBe(true)
    expect(appStore.cachedPublicSettings.site_name).toBe(site_name)
  })

  it('preserves a configured name, subtitle and logo across the page', () => {
    const wrapper = mountHome({ site_name: ' Custom ', site_logo: '/custom.svg' })
    expect(wrapper.get('h1').text()).toBe('Custom')
    expect(wrapper.get('.home-hero__overline').text()).toBe('Test subtitle')
    expect(wrapper.get('.home-brand img').attributes('src')).toBe('/custom.svg')
    expect(wrapper.get('.custom-art img').attributes('src')).toBe('/custom.svg')
    expect(wrapper.find('.hy-prism').exists()).toBe(false)
  })

  it('keeps the interactive mark when the built-in logo URL is explicitly configured', () => {
    const wrapper = mountHome({ site_name: 'HyModel', site_logo: '/logo.svg' })
    expect(wrapper.find('.hy-prism').exists()).toBe(true)
  })

  it('uses the default mark when a logo is invalid', () => {
    const wrapper = mountHome({ site_name: 'HyModel', site_logo: 'javascript:alert(1)' })
    expect(wrapper.get('.home-brand img').attributes('src')).toBe('/logo.svg')
    expect(wrapper.find('.hy-prism').exists()).toBe(true)
  })

  it('renders custom HTML ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: '<section id="custom-home">Custom home</section>',
    })

    expect(wrapper.get('#custom-home').text()).toBe('Custom home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('renders custom URL content ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: ' https://example.com/home ',
    })

    expect(wrapper.get('iframe').attributes('src')).toBe('https://example.com/home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('treats whitespace-only custom content as empty and selects compact mode', () => {
    const wrapper = mountHome({ compact_home_enabled: true, home_content: ' \n\t ' })

    expect(wrapper.get('[data-testid="compact-home"]').text()).toContain('Test site')
  })

  it.each([undefined, false])('selects the default home when compact mode is %s', (enabled) => {
    const settings = enabled === undefined ? {} : { compact_home_enabled: enabled }
    const wrapper = mountHome(settings)

    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    expect(wrapper.find('.home-hero__visual').exists()).toBe(true)
    expect(wrapper.findComponent({ name: 'SignalRibbons' }).exists()).toBe(true)
  })

  it('links unauthenticated visitors to login', () => {
    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/login')
  })

  it('links authenticated users to their dashboard', () => {
    authStore.isAuthenticated = true

    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/dashboard')
  })

  it('links administrators to the admin dashboard', () => {
    authStore.isAuthenticated = true
    authStore.isAdmin = true

    const wrapper = mountHome({ compact_home_enabled: true })
    expect(compactDestination(wrapper)).toBe('/admin/dashboard')
    expect(authStore.checkAuth).toHaveBeenCalledOnce()
    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
  })

  it('shows the model plaza link to anonymous visitors when public access is enabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('hides the model plaza link from anonymous visitors when sign-in is required', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('shows the model plaza link to authenticated visitors when sign-in is required', () => {
    authStore.isAuthenticated = true

    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('shows the model plaza link in the default home header', () => {
    const wrapper = mountHome({
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('guides new visitors to registration when registration is open', () => {
    const wrapper = mountHome({ registration_enabled: true })
    const actions = wrapper.findAllComponents(RouterLinkStub).filter((link) => link.props('to') === '/register')
    expect(actions.map(link => link.text())).toEqual(['auth.signUp', 'home.getStarted'])
  })

  it.each([true, false])('shows a registration link only to eligible guests (compact %s)', compact => {
    const settings = { registration_enabled: true, compact_home_enabled: compact }
    expect(mountHome(settings).get('.home-register').text()).toBe('auth.signUp')
    appStore.backendModeEnabled = true
    expect(mountHome(settings).find('.home-register').exists()).toBe(false)
    appStore.backendModeEnabled = false
    authStore.isAuthenticated = true
    expect(mountHome(settings).find('.home-register').exists()).toBe(false)
  })

  it('keeps the logo between the two ribbons and all three steps in one list', () => {
    const wrapper = mountHome({ site_name: 'HyModel' })
    expect(wrapper.find('.signal-ribbons .hy-prism').exists()).toBe(true)
    expect(wrapper.findAll('.signal-ribbons .ribbon')).toHaveLength(2)
    expect(wrapper.findAll('#home-flow ol > li')).toHaveLength(3)
  })

  it('keeps the home call to action on login when registration is closed', () => {
    const wrapper = mountHome({ registration_enabled: false })
    const primaryAction = wrapper.findAllComponents(RouterLinkStub).find((link) =>
      link.element.classList.contains('home-start'),
    )
    expect(wrapper.find('.home-register').exists()).toBe(false)
    expect(primaryAction?.props('to')).toBe('/login')
    expect(primaryAction?.text()).toContain('home.login')
  })

  it('hides the model plaza link when the feature is disabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: false,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })
})
