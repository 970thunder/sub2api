<template>
  <AppLayout>
    <div class="user-dashboard">
      <div v-if="loading" class="flex items-center justify-center py-12"><LoadingSpinner /></div>
      <template v-else-if="stats">
        <section class="hy-heading" aria-labelledby="dashboard-greeting">
          <h1 id="dashboard-greeting">{{ greeting }}</h1>
          <p>
            <HyIcon name="date" :size="17" />{{ todayLabel }}<i aria-hidden="true"></i>
            {{ t('dashboard.console.updated', { time: refreshedAt }) }}
            <button type="button" :aria-label="t('common.refresh')" @click="refreshAll">
              <HyIcon name="refresh" :size="16" />
            </button>
          </p>
        </section>
        <UserDashboardStats
          v-model:concealed="concealed"
          :stats="stats"
          :balance="user?.balance || 0"
          :frozen="user?.frozen_balance || 0"
          :top-up="paymentEnabled"
          :is-simple="authStore.isSimpleMode"
          :platform-quotas="platformQuotas"
        />
        <UserDashboardCharts
          v-model:startDate="startDate"
          v-model:endDate="endDate"
          v-model:granularity="granularity"
          :loading="loadingCharts"
          :trend="trendData"
          :models="modelStats"
          @dateRangeChange="loadCharts"
          @granularityChange="loadCharts"
          @refresh="refreshAll"
        />
        <div class="hy-bottomline">
          <UserDashboardRecentUsage :data="recentUsage" :loading="loadingUsage" />
          <UserDashboardQuickActions />
        </div>
      </template>
      <button v-else class="hy-retry" @click="refreshAll">{{ t('dashboard.console.failed') }}</button>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import HyIcon from '@/components/user/dashboard/HyIcon.vue'
import { ref, computed, onMounted, provide } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import UserDashboardRecentUsage from '@/components/user/dashboard/UserDashboardRecentUsage.vue'
import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'
import type { UsageLog, TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'

const authStore = useAuthStore()
const user = computed(() => authStore.user)
const stats = ref<UserStatsType | null>(null)
const loading = ref(false)
const loadingUsage = ref(false)
const loadingCharts = ref(false)
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const recentUsage = ref<UsageLog[]>([])
const platformQuotas = ref<PlatformQuotaItem[] | null>(null)

const { t, locale } = useI18n()
const paymentEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.payment))
const concealed = ref(false)
provide('hyBalanceHidden', concealed)
const displayName = computed(
  () => user.value?.username || user.value?.email?.split('@')[0] || t('dashboard.console.user')
)
const now = ref(new Date())
const greeting = computed(() => {
  const hour = now.value.getHours()
  const period = hour < 6 || hour >= 18 ? 'evening' : hour < 12 ? 'morning' : 'afternoon'
  return t(`dashboard.console.${period}`, { name: displayName.value })
})
const todayLabel = computed(() =>
  locale.value.startsWith('zh')
    ? `${now.value.getMonth() + 1} 月 ${now.value.getDate()} 日\u3000${now.value.toLocaleDateString('zh-CN', { weekday: 'long' })}`
    : now.value.toLocaleDateString(locale.value, { weekday: 'short', month: 'short', day: 'numeric' })
)
const refreshedAt = computed(() =>
  now.value.toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit', hour12: false })
)

const startDate = ref(formatDateLocalInput(new Date(Date.now() - 6 * 86400000)))
const endDate = ref(formatDateLocalInput(new Date()))
const granularity = ref('day')

const loadStats = async () => {
  loading.value = true
  try {
    await authStore.refreshUser()
    stats.value = await usageAPI.getDashboardStats()
  } catch (error) {
    console.error('Failed to load dashboard stats:', error)
  } finally {
    loading.value = false
  }
}
const loadCharts = async () => {
  loadingCharts.value = true
  try {
    const res = await Promise.all([
      usageAPI.getDashboardTrend({
        start_date: startDate.value,
        end_date: endDate.value,
        granularity: granularity.value as 'day' | 'hour'
      }),
      usageAPI.getDashboardModels({ start_date: startDate.value, end_date: endDate.value })
    ])
    trendData.value = res[0].trend || []
    modelStats.value = res[1].models || []
  } catch (error) {
    console.error('Failed to load charts:', error)
  } finally {
    loadingCharts.value = false
  }
}
const loadRecent = async () => {
  loadingUsage.value = true
  try {
    const res = await usageAPI.getByDateRange(startDate.value, endDate.value)
    recentUsage.value = res.items.slice(0, 5)
  } catch (error) {
    console.error('Failed to load recent usage:', error)
  } finally {
    loadingUsage.value = false
  }
}
const loadPlatformQuotas = async () => {
  try {
    const data = await getMyPlatformQuotas()
    platformQuotas.value = data.platform_quotas ?? []
  } catch (error) {
    console.warn('Failed to load platform quotas:', error)
    platformQuotas.value = []
  }
}
const refreshAll = () => {
  now.value = new Date()
  loadStats()
  loadCharts()
  loadRecent()
  loadPlatformQuotas()
}

onMounted(() => {
  refreshAll()
})
</script>
