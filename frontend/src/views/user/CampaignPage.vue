<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import { apiClient } from '@/api/client'
import CampaignPoster from '../campaigns/CampaignPoster.vue'
import { validPageID, type Content } from '../campaigns/catalog'

const route = useRoute()
const page = ref<Content>()
const error = ref('')
watch(() => route.params.id, async (id, _, cleanup) => {
  const controller = new AbortController()
  cleanup(() => controller.abort())
  page.value = undefined
  error.value = ''
  if (!validPageID(id)) {
    error.value = '活动地址无效'
    return
  }
  try {
    const { data } = await apiClient.get<Content>('/campaigns/pages/' + encodeURIComponent(String(id)), { signal: controller.signal })
    if (!controller.signal.aborted) page.value = data
  } catch (e) {
    if (!controller.signal.aborted) error.value = (e as {status?: number}).status === 404
      ? '活动暂未开放或已结束' : '活动加载失败，请刷新重试'
  }
}, { immediate: true })
</script>
<template>
  <AppLayout>
    <div class="mx-auto max-w-3xl">
      <CampaignPoster v-if="page" :page="page" />
      <div v-else class="card p-10 text-center" role="status">{{ error || '正在加载活动…' }}</div>
    </div>
  </AppLayout>
</template>
