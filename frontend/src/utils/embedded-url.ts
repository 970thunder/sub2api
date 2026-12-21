/**
 * Shared URL builder for iframe-embedded pages.
 * Authentication context is only added to same-origin pages. Third-party
 * embeds receive presentation metadata but never the application's bearer token.
 */

const EMBEDDED_USER_ID_QUERY_KEY = 'user_id'
const EMBEDDED_AUTH_TOKEN_QUERY_KEY = 'token'
const EMBEDDED_THEME_QUERY_KEY = 'theme'
const EMBEDDED_LANG_QUERY_KEY = 'lang'
const EMBEDDED_UI_MODE_QUERY_KEY = 'ui_mode'
const EMBEDDED_UI_MODE_VALUE = 'embedded'
const EMBEDDED_SRC_HOST_QUERY_KEY = 'src_host'
const EMBEDDED_SRC_QUERY_KEY = 'src_url'

function isJwtLike(value: string): boolean {
  const parts = value.split('.')
  return parts.length === 3 && parts.every(part => /^[A-Za-z0-9_-]+$/.test(part))
}

export function buildEmbeddedUrl(
  baseUrl: string,
  userId?: number,
  authToken?: string | null,
  theme: 'light' | 'dark' = 'light',
  lang?: string,
): string {
  if (!baseUrl) return baseUrl
  try {
    const url = new URL(baseUrl)
    const sameOrigin = typeof window !== 'undefined' && url.origin === window.location.origin

    if (sameOrigin) {
      url.searchParams.delete(EMBEDDED_USER_ID_QUERY_KEY)
      url.searchParams.delete(EMBEDDED_AUTH_TOKEN_QUERY_KEY)
      url.searchParams.delete(EMBEDDED_SRC_HOST_QUERY_KEY)
      url.searchParams.delete(EMBEDDED_SRC_QUERY_KEY)
    } else {
      if (userId && url.searchParams.get(EMBEDDED_USER_ID_QUERY_KEY) === String(userId)) {
        url.searchParams.delete(EMBEDDED_USER_ID_QUERY_KEY)
      }
      const configuredToken = url.searchParams.get(EMBEDDED_AUTH_TOKEN_QUERY_KEY) || ''
      if ((authToken && configuredToken === authToken) || isJwtLike(configuredToken)) {
        url.searchParams.delete(EMBEDDED_AUTH_TOKEN_QUERY_KEY)
      }
      if (typeof window !== 'undefined' && url.searchParams.get(EMBEDDED_SRC_HOST_QUERY_KEY) === window.location.origin) {
        url.searchParams.delete(EMBEDDED_SRC_HOST_QUERY_KEY)
        if (url.searchParams.get(EMBEDDED_SRC_QUERY_KEY)?.startsWith(window.location.origin)) {
          url.searchParams.delete(EMBEDDED_SRC_QUERY_KEY)
        }
      }
    }

    if (sameOrigin && userId) {
      url.searchParams.set(EMBEDDED_USER_ID_QUERY_KEY, String(userId))
    }
    if (sameOrigin && authToken) {
      url.searchParams.set(EMBEDDED_AUTH_TOKEN_QUERY_KEY, authToken)
    }
    url.searchParams.set(EMBEDDED_THEME_QUERY_KEY, theme)
    if (lang) {
      url.searchParams.set(EMBEDDED_LANG_QUERY_KEY, lang)
    }
    url.searchParams.set(EMBEDDED_UI_MODE_QUERY_KEY, EMBEDDED_UI_MODE_VALUE)
    // Keep source context inside this app. Third-party hosts should not receive
    // this app's JWT or a source URL that may contain sensitive route context.
    if (sameOrigin) {
      url.searchParams.set(EMBEDDED_SRC_HOST_QUERY_KEY, window.location.origin)
      url.searchParams.set(EMBEDDED_SRC_QUERY_KEY, window.location.href)
    }
    return url.toString()
  } catch {
    return baseUrl
  }
}

export function detectTheme(): 'light' | 'dark' {
  if (typeof document === 'undefined') return 'light'
  return document.documentElement.classList.contains('dark') ? 'dark' : 'light'
}
