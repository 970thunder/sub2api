import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import QRCode from 'qrcode'
import CustomPageView from '../CustomPageView.vue'

const route = reactive({ params: { id: 'qq-group' } })
const appStore = {
  publicSettingsLoaded: true,
  cachedPublicSettings: {
    custom_menu_items: [{
      id: 'qq-group',
      url: 'https://qun.qq.com/universal-share/share?ac=1&authKey=share-key&busi_data=eyJncm91cENvZGUiOiI4ODM5NTU5NTkifQ%3D%3D&user_id=1&token=hy-session-token&src_host=https%3A%2F%2Fapp.example.com',
    }],
  },
}

vi.mock('vue-router', () => ({ useRoute: () => route }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: { value: 'zh-CN' } }) }))
vi.mock('@/stores', () => ({ useAppStore: () => appStore }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAdmin: false, user: { id: 1 }, token: 'hy-session-token' }) }))
vi.mock('@/stores/adminSettings', () => ({ useAdminSettingsStore: () => ({ customMenuItems: [] }) }))
vi.mock('@/api/client', () => ({ buildApiUrl: (path: string) => `/api/v1${path}` }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('qrcode', () => ({ default: { toDataURL: vi.fn(async () => 'data:image/png;base64,group-qr') } }))

enableAutoUnmount(afterEach)

describe('QQ group custom page', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders a local group page and creates a QR from a sanitized invite link', async () => {
    const wrapper = mount(CustomPageView, { global: { stubs: { Icon: true } } })
    await flushPromises()

    expect(wrapper.find('.qq-group-page').exists()).toBe(true)
    expect(wrapper.text()).toContain('GPT杂货铺')
    expect(wrapper.text()).toContain('883955959')
    expect(wrapper.find('iframe').exists()).toBe(false)

    const invite = wrapper.get('.qq-join-button').attributes('href') || ''
    const inviteUrl = new URL(invite)
    expect(inviteUrl.origin).toBe('https://qun.qq.com')
    expect(inviteUrl.searchParams.get('authKey')).toBe('share-key')
    expect(inviteUrl.searchParams.has('user_id')).toBe(false)
    expect(inviteUrl.searchParams.has('token')).toBe(false)
    expect(inviteUrl.searchParams.has('src_host')).toBe(false)
    expect(wrapper.get('.qq-real-qr-frame img').attributes('src')).toBe('data:image/png;base64,group-qr')
  })

  it('keeps the same light QR and invitation when the dashboard switches themes', async () => {
    const root = document.documentElement
    const initialDark = root.classList.contains('dark')
    const generate = vi.mocked(QRCode.toDataURL)
    generate.mockClear()
    try {
      root.classList.remove('dark')
      const wrapper = mount(CustomPageView, { global: { stubs: { Icon: true } } })
      await flushPromises()
      const invite = wrapper.get('.qq-join-button').attributes('href')
      const image = wrapper.get('.qq-real-qr-frame img').element
      for (const dark of [true, false]) {
        root.classList.toggle('dark', dark)
        await flushPromises()
        expect(wrapper.get('.qq-real-qr-frame img').element).toBe(image)
        expect(wrapper.get('.qq-join-button').attributes('href')).toBe(invite)
      }
      expect(generate).toHaveBeenCalledTimes(1)
      expect(generate).toHaveBeenCalledWith(invite, expect.objectContaining({
        color: { dark: '#101828', light: '#ffffff' },
      }))
    } finally {
      root.classList.toggle('dark', initialDark)
    }
  })

  it('keeps the direct QQ invite available when QR generation fails', async () => {
    vi.mocked(QRCode.toDataURL).mockRejectedValueOnce(new Error('invalid share link'))
    const wrapper = mount(CustomPageView, { global: { stubs: { Icon: true } } })
    await flushPromises()

    expect(wrapper.text()).toContain('customPage.qqQrError')
    expect(wrapper.get('.qq-join-button').attributes('href')).toContain('qun.qq.com/universal-share/share')
  })
})
