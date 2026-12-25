<template>
  <div class="hy-panel">
    <div class="hy-top">
      <h3>{{ t('dashboard.quickActions') }}</h3>
    </div>
    <div class="hy-quick">
      <button @click="router.push('/keys')">
        <HyIcon name="key" :size="23" duo />{{ t('dashboard.console.key') }}
      </button>
      <button @click="router.push('/usage')">
        <HyIcon name="chart" :size="23" duo />{{ t('dashboard.console.usage') }}
      </button>
      <button v-if="canUseBatchImage" @click="router.push('/batch-image')">
        <HyIcon name="cube" :size="23" duo />{{ t('dashboard.batchImageAgent') }}
      </button>
      <button @click="router.push('/redeem')">
        <HyIcon name="gift" :size="23" duo />{{ t('dashboard.console.redeem') }}
      </button>
    </div>
  </div>
</template>
<script setup lang="ts">
import { onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import HyIcon from './HyIcon.vue'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
const router = useRouter()
const { t } = useI18n()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()

onMounted(() => {
  void refreshBatchImageAccess()
})
</script>
