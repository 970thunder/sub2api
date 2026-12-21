export const DEFAULT_SITE_NAME = 'HyModel'

// Keep the backend settings intact so custom branding can be changed at runtime.
export function displaySiteName(value?: string): string {
  const name = value?.trim()
  return !name || name.toLowerCase() === 'sub2api' ? DEFAULT_SITE_NAME : name
}

export function displaySubtitle(value: string | undefined, fallback: string): string {
  const subtitle = value?.trim()
  return subtitle && subtitle !== 'Subscription to API Conversion Platform' && subtitle !== 'AI API Gateway Platform'
    ? subtitle
    : fallback
}

// Only replace the retired public HyModel artwork. Future uploads keep their own URL.
export function displayLogo(name: string, logo: string): string {
  return name === DEFAULT_SITE_NAME && logo === '/branding/hymodel-logo-bb28a6c30229b74a.png'
    ? '/logo.svg'
    : logo
}
