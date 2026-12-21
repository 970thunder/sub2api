<template>
  <AppLayout>
    <div class="custom-page-layout" :class="{ 'has-qq-group': qqGroupShare }">
      <section v-if="qqGroupShare" class="qq-group-page">
        <div class="qq-group-shell">
          <div class="qq-group-main">
            <header class="qq-group-header">
              <span class="qq-brand-mark">HY</span>
              <span class="qq-brand-name">HyModel</span>
              <span class="qq-header-rule"></span>
              <span class="qq-header-label">COMMUNITY / QQ GROUP</span>
            </header>

            <div class="qq-group-profile">
              <div class="qq-group-avatar" aria-hidden="true"><span>GPT</span></div>
              <div class="qq-group-title-block">
                <p class="qq-overline"><span class="qq-status-dot"></span>{{ t('customPage.qqGroupBadge') }}</p>
                <h1>{{ qqGroupShare.name }}</h1>
                <p class="qq-group-subtitle">{{ t('customPage.qqGroupSubtitle') }}</p>
              </div>
            </div>

            <div class="qq-group-facts">
              <span>{{ t('customPage.qqGroupNumber') }}</span>
              <strong>{{ qqGroupShare.groupCode }}</strong>
              <button
                class="qq-copy-button"
                type="button"
                @click="copyGroupCode"
              >
                <Icon :name="copiedGroupCode ? 'check' : 'copy'" size="sm" />
                <span aria-live="polite">{{ copiedGroupCode ? t('customPage.qqCopied') : t('customPage.qqCopy') }}</span>
              </button>
            </div>

            <div class="qq-group-guide">
              <strong>{{ t('customPage.qqJoinStep') }}</strong>
              <p>{{ t('customPage.qqJoinStepDesc') }}</p>
            </div>

            <a class="qq-join-button" :href="qqGroupShare.inviteUrl" target="_blank" rel="noopener noreferrer">
              <span>{{ t('customPage.qqOpenInvite') }}</span>
              <Icon name="externalLink" size="sm" />
            </a>
            <p class="qq-group-footnote">{{ t('customPage.qqInviteFootnote') }}</p>
          </div>

          <aside class="qq-group-qr-panel" :aria-label="t('customPage.qqQrLabel')">
            <div class="qq-qr-orbit qq-qr-orbit-back" aria-hidden="true"></div>
            <div class="qq-qr-orbit qq-qr-orbit-front" aria-hidden="true"></div>
            <div class="qq-qr-heading">
              <span class="qq-qr-kicker">SCAN TO JOIN</span>
              <span class="qq-qr-signal">{{ t('customPage.qqQrKicker') }}</span>
            </div>
            <div class="qq-real-qr-frame">
              <div v-if="qqQrError" class="qq-qr-error" role="status">
                <Icon name="ban" size="lg" />
                <span>{{ t('customPage.qqQrError') }}</span>
              </div>
              <div v-else-if="!qqGroupQrCode" class="qq-qr-loading" :aria-label="t('customPage.qqQrLoading')">
                <span class="qq-qr-loading-mark"></span>
              </div>
              <img v-else :src="qqGroupQrCode" :alt="`${qqGroupShare.name} ${t('customPage.qqQrLabel')}`" />
            </div>
            <p class="qq-qr-instruction">{{ t('customPage.qqQrInstruction') }}<br /><strong>{{ t('customPage.qqApplyToJoin', { name: qqGroupShare.name }) }}</strong></p>
            <div class="qq-qr-code-line"><span>{{ t('customPage.qqGroupCodeLabel') }}</span><strong>{{ qqGroupShare.groupCode }}</strong></div>
          </aside>
        </div>
      </section>

      <div v-else class="card flex-1 min-h-0 overflow-hidden">
        <div v-if="loading" class="flex h-full items-center justify-center py-12">
          <div
            class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"
          ></div>
        </div>

        <div
          v-else-if="!menuItem"
          class="flex h-full items-center justify-center p-10 text-center"
        >
          <div class="max-w-md">
            <div
              class="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-gray-100 dark:bg-dark-700"
            >
              <Icon name="link" size="lg" class="text-gray-400" />
            </div>
            <h3 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('customPage.notFoundTitle') }}
            </h3>
            <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">
              {{ t('customPage.notFoundDesc') }}
            </p>
          </div>
        </div>

        <!-- Markdown mode with TOC -->
        <div v-else-if="isMarkdownMode" class="flex h-full overflow-hidden">
          <!-- TOC Sidebar -->
          <aside
            v-show="tocVisible"
            class="toc-sidebar"
          >
            <div class="toc-header">
              <span class="toc-title">{{ t('customPage.tableOfContents') }}</span>
              <button class="toc-close-btn" @click="tocVisible = false">
                <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 18l-6-6 6-6"/></svg>
              </button>
            </div>
            <nav class="toc-nav">
              <a
                v-for="item in tocItems"
                :key="item.id"
                :href="'#' + item.id"
                class="toc-item"
                :class="[
                  `toc-level-${item.level}`,
                  { 'toc-active': activeHeadingId === item.id }
                ]"
                @click.prevent="scrollToHeading(item.id)"
              >
                {{ item.text }}
              </a>
            </nav>
          </aside>

          <!-- TOC Toggle Button (when collapsed) -->
          <button
            v-show="!tocVisible && tocItems.length > 0"
            class="toc-toggle-btn"
            @click="tocVisible = true"
          >
            <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12h18M3 6h18M3 18h18"/></svg>
            <span class="ml-1 text-xs">{{ t('customPage.tableOfContents') }}</span>
          </button>

          <!-- Content -->
          <div
            ref="markdownContainer"
            class="markdown-page-content flex-1 h-full overflow-auto p-6 md:p-10"
            v-html="renderedHtml"
            @scroll="onContentScroll"
          ></div>
        </div>

        <!-- URL not configured -->
        <div v-else-if="!isValidUrl" class="flex h-full items-center justify-center p-10 text-center">
          <div class="max-w-md">
            <div
              class="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-gray-100 dark:bg-dark-700"
            >
              <Icon name="link" size="lg" class="text-gray-400" />
            </div>
            <h3 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('customPage.notConfiguredTitle') }}
            </h3>
            <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">
              {{ t('customPage.notConfiguredDesc') }}
            </p>
          </div>
        </div>

        <!-- Iframe embed mode -->
        <div v-else ref="embedShell" class="custom-embed-shell">
          <a
            v-if="!menuItem?.hide_open_button"
            ref="openButton"
            :href="embeddedUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="btn btn-secondary btn-sm custom-open-fab"
            :style="openButtonPosition ? { left: `${openButtonPosition.x}px`, top: `${openButtonPosition.y}px`, right: 'auto' } : undefined"
            @pointerdown="startButtonDrag"
            @pointermove="moveButtonDrag"
            @pointerup="endButtonDrag"
            @pointercancel="endButtonDrag"
            @lostpointercapture="endButtonDrag"
            @dragstart.prevent
            @click="handleOpenButtonClick"
          >
            <Icon name="externalLink" size="sm" class="mr-1.5" :stroke-width="2" />
            {{ t('customPage.openInNewTab') }}
          </a>
          <iframe
            :src="embeddedUrl"
            class="custom-embed-frame"
            allowfullscreen
          ></iframe>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useResizeObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { buildApiUrl } from '@/api/client'
import { buildEmbeddedUrl, detectTheme } from '@/utils/embedded-url'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import QRCode from 'qrcode'

interface TocItem {
  id: string
  text: string
  level: number
}

const { t, locale } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()
const adminSettingsStore = useAdminSettingsStore()

const loading = ref(false)
const pageTheme = ref<'light' | 'dark'>('light')
const renderedHtml = ref('')
const markdownContainer = ref<HTMLElement | null>(null)
const tocItems = ref<TocItem[]>([])
const tocVisible = ref(typeof window !== 'undefined' ? window.innerWidth > 768 : true)
const activeHeadingId = ref('')
const qqGroupQrCode = ref('')
const qqQrError = ref(false)
const copiedGroupCode = ref(false)
let themeObserver: MutationObserver | null = null
let markdownRequestVersion = 0
let qqQrRequestVersion = 0

const embedShell = ref<HTMLElement | null>(null)
const openButton = ref<HTMLAnchorElement | null>(null)
const openButtonPosition = ref<{ x: number; y: number } | null>(null)
let buttonDrag: { pointerId: number; startX: number; startY: number; x: number; y: number } | null = null
let suppressButtonClick = false

function setOpenButtonPosition(x: number, y: number) {
  const shell = embedShell.value
  const button = openButton.value
  if (!shell || !button) return
  openButtonPosition.value = {
    x: Math.max(0, Math.min(x, shell.clientWidth - button.offsetWidth)),
    y: Math.max(0, Math.min(y, shell.clientHeight - button.offsetHeight)),
  }
}

function startButtonDrag(event: PointerEvent) {
  if (event.button !== 0 || !event.isPrimary || !openButton.value) return
  const button = openButton.value
  suppressButtonClick = false
  buttonDrag = {
    pointerId: event.pointerId, startX: event.clientX, startY: event.clientY,
    x: button.offsetLeft, y: button.offsetTop,
  }
  // Capture keeps receiving moves when the pointer crosses the embedded iframe.
  button.setPointerCapture(event.pointerId)
}

function moveButtonDrag(event: PointerEvent) {
  if (!buttonDrag || event.pointerId !== buttonDrag.pointerId) return
  const dx = event.clientX - buttonDrag.startX
  const dy = event.clientY - buttonDrag.startY
  if (!suppressButtonClick && Math.hypot(dx, dy) < 4) return
  suppressButtonClick = true
  setOpenButtonPosition(buttonDrag.x + dx, buttonDrag.y + dy)
  event.preventDefault()
}

function endButtonDrag(event: PointerEvent) {
  if (!buttonDrag || event.pointerId !== buttonDrag.pointerId) return
  buttonDrag = null
  if (openButton.value?.hasPointerCapture(event.pointerId)) {
    openButton.value.releasePointerCapture(event.pointerId)
  }
}

function handleOpenButtonClick(event: MouseEvent) {
  if (suppressButtonClick && event.detail !== 0) event.preventDefault()
  suppressButtonClick = false
}

useResizeObserver([embedShell, openButton], () => {
  if (openButtonPosition.value) {
    setOpenButtonPosition(openButtonPosition.value.x, openButtonPosition.value.y)
  }
})

const menuItemId = computed(() => route.params.id as string)

const menuItem = computed(() => {
  const id = menuItemId.value
  const publicItems = appStore.cachedPublicSettings?.custom_menu_items ?? []
  const found = publicItems.find((item) => item.id === id) ?? null
  if (found) return found
  if (authStore.isAdmin) {
    return adminSettingsStore.customMenuItems.find((item) => item.id === id) ?? null
  }
  return null
})

const markdownSlug = computed(() => {
  const item = menuItem.value
  if (!item) return ''
  if (item.page_slug) return item.page_slug
  if (item.url?.startsWith('md:')) return item.url.slice(3)
  return ''
})

const isMarkdownMode = computed(() => !!markdownSlug.value)

interface QQGroupShareInfo {
  inviteUrl: string
  groupCode: string
  name: string
}

function readQQGroupCode(url: URL): string {
  const directCode = url.searchParams.get('groupCode') || url.searchParams.get('group_code')
  if (directCode && /^\d{5,12}$/.test(directCode)) return directCode

  const payload = url.searchParams.get('busi_data')
  if (!payload) return ''
  try {
    const base64 = payload.replace(/-/g, '+').replace(/_/g, '/')
    const paddedBase64 = base64.padEnd(Math.ceil(base64.length / 4) * 4, '=')
    const binary = window.atob(paddedBase64)
    const bytes = Uint8Array.from(binary, char => char.charCodeAt(0))
    const decoded = JSON.parse(new TextDecoder().decode(bytes)) as { groupCode?: unknown }
    return typeof decoded.groupCode === 'string' && /^\d{5,12}$/.test(decoded.groupCode)
      ? decoded.groupCode
      : ''
  } catch {
    return ''
  }
}

function getQQGroupShareInfo(raw: string): QQGroupShareInfo | null {
  try {
    const url = new URL(raw)
    if (url.protocol !== 'https:' || url.hostname !== 'qun.qq.com' || url.pathname !== '/universal-share/share') return null
    const groupCode = readQQGroupCode(url)
    if (!groupCode) return null

    for (const key of ['user_id', 'token', 'theme', 'lang', 'ui_mode', 'src_host', 'src_url']) {
      url.searchParams.delete(key)
    }

    const knownGroup = groupCode === '883955959'
      ? { name: 'GPT杂货铺' }
      : { name: 'QQ 交流群' }

    return { inviteUrl: url.toString(), groupCode, ...knownGroup }
  } catch {
    return null
  }
}

const qqGroupShare = computed(() => {
  if (!menuItem.value || isMarkdownMode.value) return null
  return getQQGroupShareInfo(menuItem.value.url)
})
const qqGroupInviteUrl = computed(() => qqGroupShare.value?.inviteUrl ?? '')

watch(qqGroupInviteUrl, async (inviteUrl) => {
  const requestVersion = ++qqQrRequestVersion
  qqGroupQrCode.value = ''
  qqQrError.value = false
  if (!inviteUrl) return
  try {
    const dataUrl = await QRCode.toDataURL(inviteUrl, {
      width: 320,
      margin: 2,
      errorCorrectionLevel: 'M',
      color: { dark: '#101828', light: '#ffffff' },
    })
    if (requestVersion === qqQrRequestVersion) qqGroupQrCode.value = dataUrl
  } catch {
    if (requestVersion === qqQrRequestVersion) {
      qqGroupQrCode.value = ''
      qqQrError.value = true
    }
  }
}, { immediate: true })

async function copyGroupCode() {
  const groupCode = qqGroupShare.value?.groupCode
  if (!groupCode) return
  try {
    await navigator.clipboard.writeText(groupCode)
    copiedGroupCode.value = true
    window.setTimeout(() => { copiedGroupCode.value = false }, 1800)
  } catch {
    copiedGroupCode.value = false
  }
}

const embeddedUrl = computed(() => {
  if (!menuItem.value || isMarkdownMode.value) return ''
  return buildEmbeddedUrl(
    menuItem.value.url,
    authStore.user?.id,
    authStore.token,
    pageTheme.value,
    locale.value,
  )
})

const isValidUrl = computed(() => {
  if (isMarkdownMode.value) return false
  const url = embeddedUrl.value
  return url.startsWith('http://') || url.startsWith('https://')
})

function generateHeadingId(text: string, index: number): string {
  const base = text
    .toLowerCase()
    .replace(/[^\w一-鿿]+/g, '-')
    .replace(/^-+|-+$/g, '')
  return base ? `${base}-${index}` : `heading-${index}`
}

function isRelativeMarkdownAsset(src: string): boolean {
  const trimmed = src.trim()
  if (!trimmed || /^[a-z][a-z0-9+.-]*:/i.test(trimmed) || trimmed.startsWith('//') || trimmed.startsWith('/')) {
    return false
  }
  const [pathPart] = trimmed.split(/([?#].*)/, 2)
  return pathPart
    .split('/')
    .filter((part) => part && part !== '.')
    .every((part) => part !== '..' && !part.includes('\\'))
}

function buildPageImageUrl(slug: string, src: string): string {
  const trimmed = src.trim()
  const [pathPart, suffix = ''] = trimmed.split(/([?#].*)/, 2)
  const encodedPath = pathPart
    .split('/')
    .filter((part) => part && part !== '.')
    .map((part) => encodeURIComponent(part))
    .join('/')
  return buildApiUrl(`/pages/${encodeURIComponent(slug)}/images/${encodedPath}${suffix}`)
}

async function fetchAndRenderMarkdown(slug: string) {
  const version = ++markdownRequestVersion
  loading.value = true
  tocItems.value = []
  activeHeadingId.value = ''
  try {
    const resp = await fetch(buildApiUrl(`/pages/${encodeURIComponent(slug)}`), {
      headers: authStore.token ? { Authorization: `Bearer ${authStore.token}` } : {},
    })
    if (version !== markdownRequestVersion) return
    if (!resp.ok) {
      renderedHtml.value = `<p class="text-red-500">${t('common.pageNotFound')}</p>`
      return
    }
    let raw = await resp.text()
    if (version !== markdownRequestVersion) return

    raw = raw.replace(
      /!\[([^\]]*)\]\(([^)]+)\)/g,
      (match, alt, src) => isRelativeMarkdownAsset(src) ? `![${alt}](${buildPageImageUrl(slug, src)})` : match
    )

    const html = marked.parse(raw) as string
    const sanitized = DOMPurify.sanitize(html, {
      ADD_TAGS: ['iframe'],
      ADD_ATTR: ['allowfullscreen', 'frameborder', 'src'],
    })

    // Inject IDs into headings and build TOC
    const toc: TocItem[] = []
    let headingIndex = 0
    const withIds = sanitized.replace(
      /<(h[1-4])[^>]*>(.*?)<\/h[1-4]>/gi,
      (_, tag: string, content: string) => {
        const level = parseInt(tag[1])
        const text = content.replace(/<[^>]+>/g, '').trim()
        const id = generateHeadingId(text, headingIndex++)
        toc.push({ id, text, level })
        return `<${tag} id="${id}">${content}</${tag}>`
      }
    )

    renderedHtml.value = withIds
    tocItems.value = toc
  } catch {
    if (version === markdownRequestVersion) {
      renderedHtml.value = '<p class="text-red-500">Failed to load page</p>'
    }
  } finally {
    if (version === markdownRequestVersion) {
      loading.value = false
      await nextTick()
      await nextTick()
      if (version === markdownRequestVersion) injectCopyButtons()
    }
  }
}

function scrollToHeading(id: string) {
  const container = markdownContainer.value
  if (!container) return
  const el = container.querySelector(`#${CSS.escape(id)}`)
  if (el) {
    el.scrollIntoView({ behavior: 'smooth', block: 'start' })
    activeHeadingId.value = id
    if (window.innerWidth <= 640) {
      tocVisible.value = false
    }
  }
}

let scrollRafId = 0
function onContentScroll() {
  if (scrollRafId) return
  scrollRafId = requestAnimationFrame(() => {
    scrollRafId = 0
    const container = markdownContainer.value
    if (!container || tocItems.value.length === 0) return

    const containerRect = container.getBoundingClientRect()
    let current = ''

    for (const item of tocItems.value) {
      const el = container.querySelector(`#${CSS.escape(item.id)}`) as HTMLElement | null
      if (el) {
        const elRect = el.getBoundingClientRect()
        if (elRect.top - containerRect.top <= 100) {
          current = item.id
        }
      }
    }
    activeHeadingId.value = current
  })
}

function injectCopyButtons() {
  const container = markdownContainer.value
  if (!container) return

  container.querySelectorAll('pre').forEach((pre) => {
    if (pre.querySelector('.copy-btn')) return
    const btn = document.createElement('button')
    btn.className = 'copy-btn'
    btn.textContent = t('customPage.copyCode')
    btn.addEventListener('click', async () => {
      const code = pre.querySelector('code')?.textContent ?? pre.textContent ?? ''
      try {
        await navigator.clipboard.writeText(code)
        btn.textContent = t('customPage.copiedCode')
        setTimeout(() => { btn.textContent = t('customPage.copyCode') }, 2000)
      } catch {
        btn.textContent = t('customPage.copyCodeFailed')
        setTimeout(() => { btn.textContent = t('customPage.copyCode') }, 2000)
      }
    })
    pre.style.position = 'relative'
    pre.appendChild(btn)
  })
}

watch(markdownSlug, (slug) => {
  if (slug) {
    fetchAndRenderMarkdown(slug)
  } else {
    markdownRequestVersion++
    loading.value = false
    renderedHtml.value = ''
    tocItems.value = []
  }
}, { immediate: true })

onMounted(async () => {
  pageTheme.value = detectTheme()

  if (typeof document !== 'undefined') {
    themeObserver = new MutationObserver(() => {
      pageTheme.value = detectTheme()
    })
    themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class'],
    })
  }

  if (appStore.publicSettingsLoaded) return
  loading.value = true
  try {
    await appStore.fetchPublicSettings()
  } finally {
    loading.value = false
  }
})

onUnmounted(() => {
  markdownRequestVersion++
  qqQrRequestVersion++
  if (themeObserver) {
    themeObserver.disconnect()
    themeObserver = null
  }
})
</script>

<style scoped>
.custom-page-layout {
  @apply flex flex-col;
  height: calc(100vh - 64px - 4rem);
}

.qq-group-page {
  --qq-surface: #fff;
  --qq-panel: #f6f8fc;
  --qq-canvas: #edf3fa;
  --qq-halo: rgb(255 148 90 / 15%);
  --qq-ink: #152038;
  --qq-muted: #526179;
  --qq-rule: rgb(48 75 112 / 15%);
  --qq-accent: #bb3d17;
  --qq-action: #c83c16;
  --qq-action-hover: #ad300f;
  --qq-on-action: #fff;
  --qq-shadow: 0 24px 70px -24px rgb(34 56 93 / 24%);
  --qq-orbit: rgb(216 86 31 / 23%);
  --qq-focus: #0369a1;
  --qq-mono: ui-monospace, Consolas, monospace;

  container-type: inline-size;
  display: flex;
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: clamp(16px, 3vw, 48px);
  border-radius: 16px;
  color: var(--qq-ink);
  background:
    radial-gradient(ellipse at 86% 12%, var(--qq-halo), transparent 49%),
    radial-gradient(ellipse at 8% 95%, rgb(77 157 248 / 10%), transparent 48%),
    var(--qq-canvas);
}

.dark .qq-group-page {
  --qq-surface: #151f32;
  --qq-panel: #1b2940;
  --qq-canvas: #0c1628;
  --qq-halo: rgb(255 126 86 / 11%);
  --qq-ink: #f5f8ff;
  --qq-muted: #afbed2;
  --qq-rule: rgb(173 197 229 / 18%);
  --qq-accent: #ff986c;
  --qq-action: #ff865b;
  --qq-action-hover: #ffa47b;
  --qq-on-action: #24120c;
  --qq-shadow: 0 24px 72px -20px rgb(0 5 17 / 55%);
  --qq-orbit: rgb(255 158 109 / 24%);
  --qq-focus: #7dd3fc;
}

.qq-group-shell {
  display: grid;
  flex: none;
  width: min(100%, 1016px);
  margin: auto;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr);
  overflow: hidden;
  border: 1px solid var(--qq-rule);
  border-radius: 28px 8px 28px 28px;
  background: var(--qq-surface);
  box-shadow: var(--qq-shadow);
}

.qq-group-main {
  display: flex;
  min-width: 0;
  flex-direction: column;
  justify-content: center;
  padding: clamp(24px, 4.5cqi, 46px);
}

.qq-group-header, .qq-group-profile, .qq-overline, .qq-group-facts,
.qq-copy-button, .qq-join-button, .qq-qr-heading, .qq-qr-code-line {
  display: flex;
  align-items: center;
  gap: 10px;
}

.qq-brand-mark { color: var(--qq-accent); font: italic 950 23px/1 system-ui; letter-spacing: -.05em; }
.qq-brand-name { font-size: 15px; font-weight: 750; }
.qq-header-rule { height: 1px; flex: 1; margin-inline: 5px; background: var(--qq-rule); }
.qq-header-label, .qq-qr-kicker, .qq-qr-code-line {
  color: var(--qq-muted);
  font: 500 11px/1.5 var(--qq-mono);
  letter-spacing: .09em;
}

.qq-group-profile { gap: 20px; margin-block: clamp(28px, 6vh, 60px) 32px; }
.qq-group-avatar {
  position: relative;
  display: grid;
  width: 82px;
  aspect-ratio: 1;
  flex: none;
  place-items: center;
  border: 1px solid rgb(255 187 125 / 58%);
  border-radius: 24px 7px 24px 24px;
  color: #fff;
  background: linear-gradient(145deg, #ff9541, #e83716 54%, #98201c);
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 30%), 0 12px 26px rgb(224 74 35 / 18%);
  transform: rotate(-3deg);
}
.qq-group-avatar::before { position: absolute; inset: 8px; border: 1px solid rgb(255 255 255 / 42%); border-radius: 17px 5px 17px 17px; content: ''; }
.qq-group-avatar span { font-size: 18px; font-weight: 900; letter-spacing: .04em; }
.qq-group-title-block { min-width: 0; }
.qq-overline { gap: 7px; color: var(--qq-accent); font-size: 12px; font-weight: 650; }
.qq-status-dot { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.qq-group-title-block h1 { margin: 5px 0 7px; color: var(--qq-ink); font-size: clamp(26px, 4cqi, 36px); font-weight: 760; line-height: 1.18; }
.qq-group-subtitle, .qq-group-guide p, .qq-qr-instruction { color: var(--qq-muted); font-size: 14px; line-height: 1.65; }
.qq-group-facts { flex-wrap: wrap; gap: 8px 16px; padding-block: 16px; border-block: 1px solid var(--qq-rule); }
.qq-group-facts > span { color: var(--qq-muted); font-size: 13px; }
.qq-group-facts > strong { font: 700 20px/1.3 var(--qq-mono); letter-spacing: .045em; }
.qq-copy-button {
  gap: 6px;
  margin-left: auto;
  padding: 0 12px;
  min-height: 36px;
  border: 1px solid var(--qq-rule);
  border-radius: 10px;
  color: var(--qq-ink);
  background: var(--qq-panel);
  font-size: 13px;
}
.qq-copy-button:hover { border-color: var(--qq-accent); color: var(--qq-accent); }
.qq-group-guide { margin: 28px 0 32px; }
.qq-group-guide strong, .qq-qr-instruction strong { color: var(--qq-ink); font-size: 16px; font-weight: 700; }
.qq-group-guide p { margin-top: 6px; }
.qq-join-button {
  justify-content: space-between;
  min-height: 52px;
  padding: 0 22px;
  border-radius: 999px;
  color: var(--qq-on-action);
  background: var(--qq-action);
  box-shadow: 0 8px 21px -9px rgb(217 59 23 / 40%);
  font-size: 15px;
  font-weight: 700;
  text-decoration: none;
}
.qq-join-button:hover { color: var(--qq-on-action); background: var(--qq-action-hover); }
.qq-copy-button:focus-visible, .qq-join-button:focus-visible { outline: 3px solid var(--qq-focus); outline-offset: 3px; }
.qq-group-footnote { margin-top: 14px; color: var(--qq-muted); font-size: 12px; line-height: 1.65; }

.qq-group-qr-panel {
  position: relative;
  isolation: isolate;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  padding: clamp(26px, 4cqi, 44px);
  border-left: 1px solid var(--qq-rule);
  background: radial-gradient(ellipse at 85% 12%, var(--qq-halo), transparent 65%), var(--qq-panel);
}
.qq-qr-heading, .qq-qr-code-line { width: min(100%, 305px); justify-content: space-between; }
.qq-qr-heading { margin-bottom: 16px; }
.qq-qr-signal { color: var(--qq-muted); font-size: 12px; }
.qq-real-qr-frame {
  display: grid;
  width: min(305px, 100%);
  aspect-ratio: 1;
  place-items: center;
  padding: 12px;
  border: 1px solid #e2e8f0;
  border-radius: 18px 6px 18px 18px;
  background: #fff;
  color-scheme: light;
  box-shadow: 0 16px 38px -12px rgb(14 26 55 / 22%);
}
.qq-real-qr-frame img { display: block; width: 100%; height: auto; image-rendering: pixelated; }
.qq-qr-loading-mark { display: block; width: 32px; height: 32px; border: 2px solid #ffdbc9; border-top-color: #c83c16; border-radius: 50%; }
.qq-qr-error { display: grid; justify-items: center; gap: 12px; padding: 14px; color: #a43a25; font-size: 14px; line-height: 1.5; text-align: center; }
.qq-qr-instruction { margin-top: 20px; text-align: center; }
.qq-qr-code-line { margin-top: 22px; padding-top: 14px; border-top: 1px solid var(--qq-rule); }
.qq-qr-code-line strong { color: var(--qq-ink); font-size: 13px; }
.qq-qr-orbit { position: absolute; z-index: -1; width: 125%; height: 31%; border: 1px solid var(--qq-orbit); border-radius: 50%; transform: rotate(-32deg); pointer-events: none; }
.qq-qr-orbit-back { top: 16%; right: -48%; }
.qq-qr-orbit-front { bottom: 15%; left: -48%; }

@keyframes qq-spin { to { transform: rotate(360deg); } }
@media (prefers-reduced-motion: no-preference) {
  .qq-qr-loading-mark { animation: qq-spin .8s linear infinite; }
  .qq-copy-button, .qq-join-button { transition: color .18s, background-color .18s, border-color .18s, transform .18s; }
  .qq-join-button:hover { transform: translateY(-2px); }
  .qq-join-button:active, .qq-copy-button:active { transform: scale(.985); }
}

.custom-page-layout.has-qq-group {
  /* AppHeader includes a 1px divider. Match the responsive main padding. */
  --qq-main-padding: 2rem;
  height: calc(100dvh - 65px - 2 * var(--qq-main-padding));
}
@media (max-width: 1023px) {
  .custom-page-layout.has-qq-group { --qq-main-padding: 1.5rem; }
  .qq-group-page { padding: 12px; }
}
@media (max-width: 767px) {
  .custom-page-layout.has-qq-group { --qq-main-padding: 1rem; }
  .qq-group-page { padding: 0; background: transparent; }
}
@media (max-height: 780px) {
  .qq-group-page { padding-block: 0; }
  .qq-group-main, .qq-group-qr-panel { padding-block: 22px; }
  .qq-group-profile { margin-block: 28px 22px; }
  .qq-group-guide { margin: 20px 0; }
  .qq-qr-code-line { display: none; }
}
@container (max-width: 760px) {
  .qq-group-main, .qq-group-qr-panel { padding-inline: 20px; }
  .qq-group-avatar { width: 64px; border-radius: 19px 6px 19px 19px; }
  .qq-group-avatar span { font-size: 15px; }
  .qq-group-subtitle { font-size: 12px; }
  .qq-group-facts { gap: 8px; }
  .qq-group-facts > strong { font-size: 17px; }
  .qq-group-profile { gap: 14px; }
}
@container (max-width: 635px) {
  .qq-group-shell { width: min(100%, 520px); grid-template-columns: minmax(0, 1fr); border-radius: 20px 6px 20px 20px; }
  .qq-group-main, .qq-group-qr-panel { padding: clamp(14px, 5cqi, 22px); }
  .qq-group-profile { margin-block: 20px 16px; }
  .qq-group-facts { padding-block: 10px; border-bottom: 0; }
  .qq-copy-button { min-height: 40px; }
  .qq-group-guide, .qq-qr-code-line, .qq-qr-heading { display: none; }
  .qq-join-button { min-height: 46px; }
  .qq-group-footnote { margin-top: 10px; }
  .qq-group-qr-panel { border-top: 1px solid var(--qq-rule); border-left: 0; }
  .qq-real-qr-frame { width: min(100%, clamp(236px, 35dvh, 305px)); }
  .qq-qr-instruction { margin-top: 12px; }
  @media (max-height: 800px) {
    .qq-group-header, .qq-qr-instruction br, .qq-qr-instruction strong { display: none; }
    .qq-group-profile { margin-top: 0; }
    .qq-group-main, .qq-group-qr-panel { padding-block: 14px; }
  }
}
@container (max-width: 360px) {
  .qq-header-label { display: none; }
  .qq-copy-button { padding-inline: 8px; }
}
@container (max-width: 320px) {
  .qq-group-subtitle { display: none; }
  .qq-group-facts > strong { font-size: 16px; }
}

.toc-sidebar {
  @apply flex flex-col h-full border-r border-gray-200 dark:border-dark-600 bg-gray-50 dark:bg-dark-800;
  width: min(240px, 30%);
  min-width: 160px;
  max-width: 280px;
  overflow: hidden;
}

@media (max-width: 640px) {
  .toc-sidebar {
    position: absolute;
    left: 0;
    top: 0;
    z-index: 20;
    width: 70%;
    max-width: 240px;
    height: 100%;
    box-shadow: 2px 0 8px rgba(0, 0, 0, 0.1);
  }
}

.toc-header {
  @apply flex items-center justify-between px-4 py-3 border-b border-gray-200 dark:border-dark-600;
}

.toc-title {
  @apply text-sm font-semibold text-gray-700 dark:text-dark-200;
}

.toc-close-btn {
  @apply p-1 rounded text-gray-400 hover:text-gray-600 dark:hover:text-dark-200 hover:bg-gray-200 dark:hover:bg-dark-600 transition-colors;
}

.toc-nav {
  @apply flex-1 overflow-y-auto py-2 px-2;
}

.toc-item {
  @apply block px-2 py-1.5 text-sm rounded transition-colors truncate;
  @apply text-gray-600 dark:text-dark-300 hover:text-gray-900 dark:hover:text-white hover:bg-gray-200 dark:hover:bg-dark-600;
}

.toc-item.toc-active {
  @apply text-primary-600 dark:text-primary-400 bg-primary-50 dark:bg-primary-900/20 font-medium;
}

.toc-level-1 { padding-left: 8px; }
.toc-level-2 { padding-left: 20px; }
.toc-level-3 { padding-left: 32px; }
.toc-level-4 { padding-left: 44px; }

.toc-toggle-btn {
  @apply absolute left-2 top-2 z-10 flex items-center px-2 py-1.5 rounded-md text-sm;
  @apply bg-white dark:bg-dark-700 border border-gray-200 dark:border-dark-500;
  @apply text-gray-600 dark:text-dark-300 hover:bg-gray-100 dark:hover:bg-dark-600;
  @apply shadow-sm transition-colors cursor-pointer;
}

.custom-embed-shell {
  @apply relative;
  @apply h-full w-full overflow-hidden rounded-2xl;
  @apply bg-gradient-to-b from-gray-50 to-white dark:from-dark-900 dark:to-dark-950;
  @apply p-0;
}

.custom-open-fab {
  @apply absolute right-3 top-3 z-10 w-max max-w-full touch-none select-none transition-colors;
  @apply shadow-sm backdrop-blur supports-[backdrop-filter]:bg-white/80 dark:supports-[backdrop-filter]:bg-dark-800/80;
}

.custom-embed-frame {
  display: block;
  margin: 0;
  width: 100%;
  height: 100%;
  border: 0;
  border-radius: 0;
  box-shadow: none;
  background: transparent;
}
</style>

<style>
.markdown-page-content {
  line-height: 1.7;
  color: inherit;
}
.markdown-page-content h1 { @apply text-3xl font-bold mt-8 mb-4 pb-2 border-b border-gray-200 dark:border-dark-600; }
.markdown-page-content h2 { @apply text-2xl font-bold mt-6 mb-3; }
.markdown-page-content h3 { @apply text-xl font-semibold mt-5 mb-2; }
.markdown-page-content h4 { @apply text-lg font-semibold mt-4 mb-2; }
.markdown-page-content p { @apply mb-4; }
.markdown-page-content ul { @apply list-disc pl-6 mb-4; }
.markdown-page-content ol { @apply list-decimal pl-6 mb-4; }
.markdown-page-content li { @apply mb-1; }
.markdown-page-content a { @apply text-primary-500 hover:text-primary-600 underline; }
.markdown-page-content blockquote { @apply border-l-4 border-gray-300 dark:border-dark-500 pl-4 italic text-gray-600 dark:text-dark-300 my-4; }
.markdown-page-content img { @apply max-w-full h-auto rounded-lg my-4; }
.markdown-page-content table { @apply w-full border-collapse my-4; }
.markdown-page-content th { @apply border border-gray-300 dark:border-dark-500 px-3 py-2 bg-gray-50 dark:bg-dark-700 font-semibold text-left; }
.markdown-page-content td { @apply border border-gray-300 dark:border-dark-500 px-3 py-2; }
.markdown-page-content code { @apply bg-gray-100 dark:bg-dark-700 px-1.5 py-0.5 rounded text-sm font-mono; }
.markdown-page-content pre { @apply bg-gray-900 dark:bg-dark-900 text-gray-100 p-4 rounded-lg overflow-x-auto my-4 relative; }
.markdown-page-content pre code { @apply bg-transparent p-0 text-inherit; }
.markdown-page-content hr { @apply my-6 border-gray-200 dark:border-dark-600; }

.copy-btn {
  position: absolute;
  top: 8px;
  right: 8px;
  padding: 4px 10px;
  font-size: 12px;
  border-radius: 4px;
  background: rgba(255, 255, 255, 0.15);
  color: #e2e8f0;
  border: 1px solid rgba(255, 255, 255, 0.2);
  cursor: pointer;
  opacity: 0;
  transition: opacity 0.2s, background 0.2s;
  font-family: inherit;
}
.copy-btn:hover { background: rgba(255, 255, 255, 0.25); }
pre:hover .copy-btn { opacity: 1; }
</style>
