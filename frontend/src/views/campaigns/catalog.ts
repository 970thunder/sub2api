export const phases = {
  live: '进行中', scheduled: '已定时', draft: '草稿', paused: '已暂停', ended: '已结束', archived: '已归档'
} as const
export type Phase = keyof typeof phases
export const themes = { ocean: '潮汐蓝', iris: '星雾紫', sunset: '日落橙' }
export const targets = {
  '': '不显示按钮', '/keys': '管理 API 密钥', '/usage': '查看用量', '/redeem': '前往兑换',
  '/purchase': '前往充值', '/coupons': '我的优惠券'
}
export interface Summary {
  id: string
  kind: 'page' | 'special'
  title: string
  summary: string
  theme: keyof typeof themes
  state: 'draft' | 'published' | 'paused' | 'archived'
  opens: string
  closes: string
  revision: number
}
export interface Content extends Pick<Summary, 'title' | 'summary' | 'theme' | 'opens' | 'closes'> {
  body: string
  target: keyof typeof targets
}
export interface Page extends Summary, Content {
  server: string
  audit: { action: string; actor: number; reason: string; revision: number; created_at: string }[]
}
export function phase(row: Pick<Summary,'state'|'opens'|'closes'>, now: number): Phase {
  if (row.state === 'archived' || row.state === 'draft') return row.state
  if (now >= Date.parse(row.closes)) return 'ended'
  if (row.state === 'paused') return 'paused'
  return now < Date.parse(row.opens) ? 'scheduled' : 'live'
}
export function beijingInput(iso: string) {
  return new Date(Date.parse(iso) + 8 * 3600000).toISOString().slice(0,16)
}
export function displayTime(iso: string) {
  return iso ? beijingInput(iso).replace('T',' ') : '待设置'
}
export function asUTC(value: string) {
  const ms = Date.parse(value + ':00+08:00')
  return Number.isFinite(ms) ? new Date(ms).toISOString() : ''
}
export const managePath = (row: Summary) => row.kind === 'page'
  ? '/admin/campaigns/pages/' + row.id : '/admin/campaigns/' + row.id
export const publicPath = (row: Summary) => row.kind === 'page'
  ? '/events/pages/' + row.id : '/events/' + row.id
export function validPageID(value: unknown): value is string {
  return typeof value === 'string' && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(value)
}
