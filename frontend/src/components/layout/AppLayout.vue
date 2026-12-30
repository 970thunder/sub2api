<template>
  <div
    class="user-shell-root min-h-screen bg-gray-50 dark:bg-dark-950"
    :class="{ 'user-shell-console': consoleTheme, 'hy-subpage': consoleTheme && !isDashboard }"
    :style="{ '--hy-sidebar-width': sidebarCollapsed ? '72px' : '215px' }"
  >
    <!-- Background Decoration -->
    <DashboardSky v-if="consoleTheme" />
    <template v-else>
      <div class="user-shell-aura pointer-events-none fixed inset-0" aria-hidden="true"></div>
      <div class="user-shell-grid pointer-events-none fixed inset-0" aria-hidden="true"></div>
      <div class="pointer-events-none fixed inset-0 bg-mesh-gradient opacity-60"></div>
    </template>

    <!-- Sidebar -->
    <AppSidebar :console-theme="consoleTheme && !isAdmin" />

    <!-- Main Content Area -->
    <div
      class="user-shell-content relative min-h-screen transition-all duration-300"
      :class="[sidebarCollapsed ? 'lg:ml-[72px]' : 'lg:ml-64']"
    >
      <!-- Header -->
      <AppHeader :console-theme="consoleTheme" :show-page-heading="consoleTheme && !isDashboard && route.name !== 'NewYear2027' && route.name !== 'MyCoupons'" />

      <!-- Main Content -->
      <main class="user-shell-main p-4 md:p-6 lg:p-8">
        <NewYearEntry v-if="!isAdmin" />
        <slot />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import '@/styles/user-shell.css'
import '@/styles/hy-dashboard.css'
import '@/styles/hy-subpage.css'
import DashboardSky from '@/components/user/dashboard/DashboardSky.vue'
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import NewYearEntry from '@/components/user/NewYearEntry.vue'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'

const appStore = useAppStore()
const authStore = useAuthStore()
const route = useRoute()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const isAdmin = computed(() => authStore.isAdmin)
const isDashboard = computed(() => route.name === 'Dashboard')
// Keep the personal dashboard available to admins without reskinning the admin workspace.
const consoleTheme = computed(() => !route.meta.requiresAdmin && (!isAdmin.value || isDashboard.value))

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: true
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>
