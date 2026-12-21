<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="flex min-h-screen flex-col bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <header class="border-b border-gray-200 px-4 py-4 sm:px-6 dark:border-dark-800">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <img
            :src="siteLogo || '/logo.svg'"
            alt="Logo"
            class="h-9 w-9 shrink-0 rounded-lg object-contain"
          />
          <span class="min-w-0 truncate text-base font-semibold">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="flex h-10 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-500 hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <button
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link v-if="showRegistration" to="/register" class="home-register">
            {{ t('auth.signUp') }}
          </router-link>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex min-h-10 shrink-0 items-center justify-center rounded-lg bg-gray-900 px-4 py-2 text-sm font-medium text-white hover:bg-gray-800 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="min-w-0 max-w-2xl text-center">
        <img
          :src="siteLogo || '/logo.svg'"
          alt="Logo"
          class="mx-auto mb-6 h-20 w-20 rounded-2xl object-contain"
        />
        <h1 class="[overflow-wrap:anywhere] text-3xl font-bold md:text-4xl">{{ siteName }}</h1>
        <p class="mt-4 whitespace-pre-wrap [overflow-wrap:anywhere] text-base text-gray-600 dark:text-dark-300">{{ siteSubtitle }}</p>
        <router-link
          :to="isAuthenticated ? dashboardPath : '/login'"
          class="mt-8 inline-flex min-h-10 items-center justify-center rounded-lg bg-primary-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-primary-700"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
        </router-link>
      </div>
    </main>

    <footer class="min-w-0 border-t border-gray-200 px-4 py-5 text-center text-sm text-gray-500 [overflow-wrap:anywhere] sm:px-6 dark:border-dark-800 dark:text-dark-400">
      &copy; {{ currentYear }} {{ siteName }}
    </footer>
  </div>

  <!-- Default Home Page -->
  <div
    v-else
    ref="experienceRoot"
    class="home-experience"
    @pointerdown="igniteTear"
  >
    <header class="home-header">
      <nav class="home-nav">
        <router-link to="/" class="home-brand" :aria-label="siteName">
          <img :src="siteLogo || '/logo.svg'" alt="" class="home-brand__mark" />
          <span>{{ siteName }}</span>
        </router-link>

        <div class="home-nav__actions">
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="home-nav__link">
            {{ t('home.docs') }}
          </a>
          <router-link v-if="showModelPlazaEntry" to="/model-plaza" class="home-nav__link">
            {{ t('nav.modelPlaza') }}
          </router-link>
          <LocaleSwitcher />
          <button
            type="button"
            class="home-theme"
            :aria-label="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon :name="isDark ? 'sun' : 'moon'" size="md" />
          </button>
          <router-link v-if="showRegistration" to="/register" class="home-register">
            {{ t('auth.signUp') }}
          </router-link>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="home-login"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
            <Icon name="arrowRight" size="sm" />
          </router-link>
        </div>
      </nav>
    </header>

    <main class="home-main">
      <section class="home-hero" aria-labelledby="home-title">
        <div class="home-hero__copy">
          <p v-if="customSubtitle" class="home-hero__overline">
            {{ customSubtitle }}
          </p>
          <h1 id="home-title">
            <template v-if="siteName === DEFAULT_SITE_NAME"><span class="hy-accent">Hy</span>Model</template>
            <template v-else>{{ siteName }}</template>
            <span class="type-slice" aria-hidden="true" :data-glitch="siteName"></span>
          </h1>
          <p class="home-hero__headline">{{ t('home.heroSubtitle') }}</p>
          <p class="home-hero__description">{{ t('home.heroDescription') }}</p>

          <div class="home-hero__actions">
            <router-link
              :to="primaryActionPath"
              class="home-start"
              @click="transmitRequest"
            >
              <span>{{ primaryActionLabel }}</span>
              <span class="type-slice" aria-hidden="true" :data-glitch="primaryActionLabel"></span>
              <span class="home-start__arrow"><Icon name="arrowRight" size="md" /></span>
            </router-link>
            <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="home-docs-link">
              {{ t('home.viewDocs') }}
              <Icon name="arrowRight" size="sm" />
            </a>
          </div>
        </div>

        <div ref="ribbonStage" class="home-hero__visual" aria-hidden="true"
          @pointermove="trackPointer" @pointerleave="resetPointer">
          <SignalRibbons ref="signalRibbons" @click="transmitRequest">
            <BrandSculpture :name="siteName" :logo="siteLogo" />
          </SignalRibbons>
        </div>
      </section>

      <section id="home-flow" class="home-capabilities" aria-labelledby="steps-title">
        <h2 id="steps-title" class="home-capabilities__intro">
          {{ t('home.solutions.subtitle') }}
          <svg aria-hidden="true" viewBox="0 0 72 56" preserveAspectRatio="none">
            <path fill="currentColor" d="M0 0C36 0 22 56 72 56H0Z" />
          </svg>
        </h2>
        <ol class="home-capability-list">
          <li v-for="(step, index) in steps" :key="step" class="home-capability-row">
            <span class="home-capability-row__index" aria-hidden="true">0{{ index + 1 }}</span>
            <div>
              <h3>{{ t(`home.features.${step}`) }}</h3>
              <p>{{ t(`home.features.${step}Desc`) }}</p>
            </div>
          </li>
        </ol>
      </section>
    </main>

    <footer class="home-footer">
      <router-link to="/" class="home-footer__brand">
        <img :src="siteLogo || '/logo.svg'" alt="" />
        <span>{{ siteName }}</span>
      </router-link>
      <span>© {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}</span>
      <div class="home-footer__links">
        <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer">{{ t('home.docs') }}</a>
        <a :href="githubUrl" target="_blank" rel="noopener noreferrer">GitHub</a>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { DEFAULT_SITE_NAME, displayLogo, displaySiteName, displaySubtitle } from '@/utils/siteName'
import BrandSculpture from '@/components/landing/BrandSculpture.vue'
import SignalRibbons from '@/components/landing/SignalRibbons.vue'
import '@/styles/kinetic-interface.css'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const { t } = useI18n()

const authStore = useAuthStore()
const appStore = useAppStore()
const experienceRoot = ref<HTMLElement | null>(null)
const ribbonStage = ref<HTMLElement | null>(null)
const signalRibbons = ref<{ $el: HTMLElement } | null>(null)
const steps = ['unifiedGateway', 'multiAccount', 'balanceQuota'] as const
const motionPreference = window.matchMedia('(prefers-reduced-motion: reduce)')
let pointerFrame = 0
let ripTimer: ReturnType<typeof setTimeout> | undefined
let transmissionTimer: ReturnType<typeof setTimeout> | undefined

// Site settings - directly from appStore (already initialized from injected config)
const siteName = computed(() => displaySiteName(appStore.cachedPublicSettings?.site_name ?? appStore.siteName))
const siteLogo = computed(() => displayLogo(siteName.value, sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true })))
const customSubtitle = computed(() => displaySubtitle(appStore.cachedPublicSettings?.site_subtitle, ''))
const siteSubtitle = computed(() => customSubtitle.value || t('home.gatewayLabel'))
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

// Check if homeContent is a URL (for iframe display)
const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

// Theme
const isDark = ref(document.documentElement.classList.contains('dark'))

// GitHub URL
const githubUrl = 'https://github.com/Wei-Shaw/sub2api'

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => isAdmin.value ? '/admin/dashboard' : '/dashboard')
const showRegistration = computed(() =>
  !isAuthenticated.value &&
  !appStore.backendModeEnabled &&
  appStore.cachedPublicSettings?.registration_enabled === true
)
const primaryActionPath = computed(() => isAuthenticated.value ? dashboardPath.value : showRegistration.value ? '/register' : '/login')
const primaryActionLabel = computed(() => isAuthenticated.value
  ? t('home.goToDashboard')
  : showRegistration.value ? t('home.getStarted') : t('home.login'))


// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

// Toggle theme
function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

function trackPointer(event: PointerEvent): void {
  if (motionPreference.matches || event.pointerType === 'touch' || pointerFrame) return
  const bounds = ribbonStage.value?.getBoundingClientRect()
  if (!bounds) return
  const x = event.clientX - bounds.left - bounds.width / 2
  const y = event.clientY - bounds.top - bounds.height / 2
  pointerFrame = requestAnimationFrame(() => {
    ribbonStage.value?.style.setProperty('--shift-x', `${Math.max(-15, Math.min(15, x * .035))}px`)
    ribbonStage.value?.style.setProperty('--shift-y', `${Math.max(-12, Math.min(12, y * .035))}px`)
    pointerFrame = 0
  })
}

function resetPointer(): void {
  cancelAnimationFrame(pointerFrame)
  pointerFrame = 0
  ribbonStage.value?.style.removeProperty('--shift-x')
  ribbonStage.value?.style.removeProperty('--shift-y')
}

function transmitRequest(): void {
  const stage = signalRibbons.value?.$el
  if (!stage || motionPreference.matches) return
  stage.classList.remove('is-sending')
  void stage.offsetWidth
  stage.classList.add('is-sending')
  if (transmissionTimer) clearTimeout(transmissionTimer)
  transmissionTimer = setTimeout(() => stage.classList.remove('is-sending'), 1000)
}

function igniteTear(event: PointerEvent): void {
  const root = experienceRoot.value
  if (!root || motionPreference.matches || event.pointerType === 'touch' || event.button !== 0) return
  root.style.setProperty('--tear-x', `${event.clientX}px`)
  root.style.setProperty('--tear-y', `${event.clientY}px`)
  root.classList.remove('is-tearing')
  void root.offsetWidth
  root.classList.add('is-tearing')
  if (ripTimer) clearTimeout(ripTimer)
  ripTimer = setTimeout(() => root.classList.remove('is-tearing'), 680)
}

onMounted(() => {
  // Check auth state
  authStore.checkAuth()

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})

onUnmounted(() => {
  cancelAnimationFrame(pointerFrame)
  if (ripTimer) clearTimeout(ripTimer)
  if (transmissionTimer) clearTimeout(transmissionTimer)
})
</script>
