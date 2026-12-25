<template>
  <div class="hy-panel">
    <div class="hy-top">
      <h3>{{ t('dashboard.recentUsage') }}</h3>
      <router-link class="hy-all" to="/usage"
        >{{ t('dashboard.viewAllUsage') }} <HyIcon name="arrow" :size="15"
      /></router-link>
    </div>
    <div v-if="loading" class="hy-empty"><LoadingSpinner /></div>
    <div v-else-if="!data.length" class="hy-empty">{{ t('dashboard.noUsageRecords') }}</div>
    <div v-else class="hy-history">
      <div>{{ t('dashboard.model') }}</div>
      <div>Token</div>
      <div>{{ t('dashboard.console.spend') }}</div>
      <div>{{ t('dashboard.console.time') }}</div>
      <template v-for="log in data" :key="log.id">
        <div class="truncate" :title="log.model">{{ log.model }}</div>
        <div>{{ (log.input_tokens + log.output_tokens).toLocaleString() }}</div>
        <div>${{ formatCost(log.actual_cost) }}</div>
        <div :title="formatDateTime(log.created_at)">
          {{ new Date(log.created_at).toLocaleTimeString('en-GB') }}
        </div>
      </template>
    </div>
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import HyIcon from './HyIcon.vue'
import { formatDateTime } from '@/utils/format'
import type { UsageLog } from '@/types'

defineProps<{
  data: UsageLog[]
  loading: boolean
}>()
const { t } = useI18n()
const formatCost = (c: number) => c.toFixed(4)
</script>
