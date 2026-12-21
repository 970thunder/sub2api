<template>
  <div ref="authRoot" class="auth-experience" @pointerdown="igniteAuthTear">
    <SignalField class="auth-experience__field" />

    <header class="auth-header">
      <router-link to="/" class="auth-brand" :aria-label="siteName">
        <img :src="siteLogo || '/logo.svg'" alt="" />
        <span>{{ siteName }}</span>
      </router-link>
      <div class="auth-header__actions">
        <LocaleSwitcher />
        <button
          type="button"
          class="auth-theme"
          :aria-label="isDark ? t('home.switchToLight') : t('home.switchToDark')"
          @click="toggleTheme"
        >
          <Icon :name="isDark ? 'sun' : 'moon'" size="md" />
        </button>
        <router-link to="/" class="auth-home-link" :aria-label="t('home.backHome')">
          <Icon name="arrowLeft" size="sm" />
          <span>HOME</span>
        </router-link>
      </div>
    </header>

    <main class="auth-layout__main">
      <section class="auth-story" :aria-label="siteName">
        <div class="auth-story__visual" aria-hidden="true">
          <SignalField class="auth-story__field" />
          <BrandSculpture :name="siteName" :logo="siteLogo" />
        </div>
        <div class="auth-story__copy">
          <p class="auth-story__subtitle">{{ siteSubtitle }}</p>
          <h1>
            <template v-if="siteName === DEFAULT_SITE_NAME"><span class="hy-accent">Hy</span>Model</template>
            <template v-else>{{ siteName }}</template>
          </h1>
          <p class="auth-story__line">{{ t('home.heroSubtitle') }}</p>
          <span class="auth-story__rule"></span>
          <span class="auth-story__descriptor">{{ t('home.heroDescription') }}</span>
        </div>
        <span class="auth-story__folio" aria-hidden="true">{{ currentYear }} / {{ siteName.toUpperCase() }}</span>
      </section>

      <section class="auth-form-column" aria-label="Account access">
        <div class="auth-form-column__topline">
          <span>{{ siteName }}</span>
          <span class="auth-form-column__line"></span>
          <span>ACCOUNT ACCESS</span>
        </div>
        <div class="auth-form-surface">
          <slot />
        </div>
        <div class="auth-form-footer">
          <div class="auth-form-footer__link"><slot name="footer" /></div>
          <span>© {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}</span>
        </div>
      </section>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { sanitizeUrl } from '@/utils/url'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { DEFAULT_SITE_NAME, displayLogo, displaySiteName, displaySubtitle } from '@/utils/siteName'
import BrandSculpture from '@/components/landing/BrandSculpture.vue'
import SignalField from '@/components/landing/SignalField.vue'
import '@/styles/kinetic-interface.css'

const { t } = useI18n()
const appStore = useAppStore()
const siteName = computed(() => displaySiteName(appStore.cachedPublicSettings?.site_name ?? appStore.siteName))
const siteLogo = computed(() => displayLogo(siteName.value, sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true })))
const siteSubtitle = computed(() => displaySubtitle(appStore.cachedPublicSettings?.site_subtitle, t('home.gatewayLabel')))
const currentYear = new Date().getFullYear()
const authRoot = ref<HTMLElement | null>(null)
const isDark = ref(document.documentElement.classList.contains('dark'))
let authRipTimer: ReturnType<typeof setTimeout> | undefined

function toggleTheme(): void {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

function igniteAuthTear(event: PointerEvent): void {
  if (event.pointerType === 'touch' || !authRoot.value || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
  authRoot.value.style.setProperty('--tear-y', `${event.clientY}px`)
  authRoot.value.classList.remove('is-tearing')
  void authRoot.value.offsetWidth
  authRoot.value.classList.add('is-tearing')
  if (authRipTimer) clearTimeout(authRipTimer)
  authRipTimer = setTimeout(() => authRoot.value?.classList.remove('is-tearing'), 680)
}

onMounted(() => {
  appStore.fetchPublicSettings()
})

onUnmounted(() => {
  if (authRipTimer) clearTimeout(authRipTimer)
})
</script>
