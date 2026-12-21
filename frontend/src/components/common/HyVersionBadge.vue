<template>
  <div ref="root" class="relative min-w-0 max-w-full" @keydown.esc="close" @focusout="onFocusOut">
    <span v-if="!auth.isAdmin" class="block truncate text-xs text-gray-500 dark:text-dark-400" :title="full">{{ short }}</span>
    <template v-else>
      <button ref="trigger" type="button" class="inline-flex max-w-full items-center gap-1.5 rounded-md bg-gray-100 px-2 py-1 text-xs font-medium text-gray-700 transition hover:bg-gray-200 dark:bg-dark-800 dark:text-dark-200 dark:hover:bg-dark-700"
        :aria-expanded="open" :title="full" :aria-label="t('version.hyTitle') + ' ' + full" @click="open = !open">
        <span class="truncate">{{ short || '…' }}</span>
        <span v-if="app.hasUpdate" class="h-2 w-2 shrink-0 rounded-full bg-amber-500" :title="t('version.hyPending')" />
        <Icon v-else name="shield" size="xs" class="shrink-0 text-emerald-600 dark:text-emerald-400" />
      </button>
      <Transition name="hy-pop">
        <section v-if="open" :aria-label="t('version.hyTitle')" class="absolute -left-12 z-50 mt-2 max-h-[calc(100dvh-5rem)] w-72 max-w-[calc(100vw-2rem)] overflow-y-auto whitespace-normal rounded-2xl border border-gray-200 bg-white p-4 text-xs text-gray-600 shadow-xl dark:border-dark-700 dark:bg-dark-800 dark:text-dark-300">
          <div class="flex items-center justify-between gap-2">
            <h2 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('version.hyTitle') }}</h2>
            <span class="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2 py-1 font-medium text-emerald-800 dark:bg-emerald-400/10 dark:text-emerald-300">
              <Icon name="shield" size="xs" />{{ t('version.hyProtected') }}
            </span>
          </div>
          <dl class="my-4 space-y-2.5">
            <div class="flex justify-between gap-4"><dt class="shrink-0">{{ t('version.currentVersion') }}</dt><dd class="break-all text-right font-mono font-semibold text-gray-900 dark:text-white">{{ full || '—' }}</dd></div>
            <div class="flex justify-between gap-4"><dt class="shrink-0">{{ t('version.hyUpstream') }}</dt><dd class="break-all text-right font-mono">{{ upstream || '—' }}</dd></div>
          </dl>
          <div class="rounded-xl bg-gray-50 p-3 leading-relaxed dark:bg-dark-900">
            <p role="status" class="mb-1 font-medium" :class="app.hasUpdate || app.versionWarning ? 'text-amber-700 dark:text-amber-300' : 'text-gray-900 dark:text-white'">{{ status }}</p>
            {{ t('version.hyHint') }}
          </div>
          <div class="mt-4 flex flex-wrap items-center justify-between gap-2">
            <a class="inline-flex items-center gap-1 py-2 text-primary-700 hover:underline dark:text-primary-300" :href="releases" target="_blank" rel="noopener noreferrer">
              {{ t('version.viewChangelog') }}<Icon name="externalLink" size="xs" />
            </a>
            <button type="button" class="inline-flex items-center justify-center gap-1.5 rounded-lg bg-gray-900 px-3 py-2 font-medium text-white hover:bg-gray-700 aria-disabled:opacity-60 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
              :aria-disabled="app.versionLoading" @click="!app.versionLoading && app.fetchVersion(true)">
              <Icon name="refresh" size="xs" :class="{ 'motion-safe:animate-spin': app.versionLoading }" />{{ t('version.hyCheck') }}
            </button>
          </div>
        </section>
      </Transition>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { onClickOutside } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ version?: string }>()
const app = useAppStore()
const auth = useAuthStore()
const { t } = useI18n()
const root = ref<HTMLElement>()
const trigger = ref<HTMLButtonElement>()
const open = ref(false)
const format = (v?: string) => v?.trim() ? 'v' + v.trim().replace(/^v(?=\d)/i, '') : ''
const full = computed(() => format((auth.isAdmin && app.currentVersion) || props.version))
const short = computed(() => full.value.length > 18 ? full.value.match(/^v\d+\.\d+\.\d+/)?.[0] ?? full.value : full.value)
const upstream = computed(() => app.versionWarning && !app.releaseInfo ? '' : format(app.latestVersion))
const releases = computed(() => 'https://github.com/Wei-Shaw/sub2api/releases' +
  (/^v\d+\.\d+\.\d+$/.test(upstream.value) ? '/tag/' + upstream.value : ''))
const status = computed(() => {
  if (app.versionLoading) return t('version.hyChecking')
  if (app.versionWarning || !upstream.value) return t('version.hyUnavailable')
  return app.hasUpdate ? t('version.hyPending') : t('version.hySynced')
})

function close() {
  open.value = false
  trigger.value?.focus()
}
function onFocusOut(event: FocusEvent) {
  if (event.relatedTarget && !root.value?.contains(event.relatedTarget as Node)) open.value = false
}
onClickOutside(root, () => { open.value = false })
watch(() => auth.isAdmin, admin => {
  open.value = false
  if (admin) void app.fetchVersion(false)
}, { immediate: true })
</script>

<style scoped>
@media (prefers-reduced-motion: no-preference) {
  .hy-pop-enter-active, .hy-pop-leave-active { transition: opacity .16s ease, transform .16s ease; }
  .hy-pop-enter-from, .hy-pop-leave-to { opacity: 0; transform: translateY(-4px); }
}
</style>
