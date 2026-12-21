import { apiClient } from '../client'

export type Sort = 'amount' | 'tokens' | 'requests' | 'balance'
export type Trend = Exclude<Sort, 'balance'> | 'active' | 'joined'
export type Alert = 'debt' | 'low' | 'quiet' | 'new' | 'surge'
export interface Person {
  id: number
  name: string
  balance: number
  last_used: string | null
  amount: number
  requests: number
  tokens: number
  subscription: number
  wallet: number
}
interface Overview {
  assets: Record<'balance' | 'users' | 'positive' | 'negative' | 'frozen' | 'debtors' | 'funded' | 'zeros' | 'average' | 'median' | 'admin_balance', number>
  spend: Record<'annual' | 'monthly' | 'active' | 'previous_month', number>
  monthly_complete: boolean
  previous_complete: boolean
  active_complete: boolean
  spark: {amount: number; active: number}[] | null
}
export interface Sections {
  overview: Overview
  ranking: {rows: (Person & {share: number})[]; total: number; amount: number}
  insights: {
    bands: number[]
    debt: number
    concentration: Record<'total' | 'top1' | 'top5' | 'top10', number>
    alerts: (Pick<Person, 'id' | 'name' | 'balance'> & {category: Alert; value: number})[]
  }
  trends: {
    unit: 'hour' | 'day' | 'month'
    compare: boolean
    points: {label: string; current_values: Record<Trend, number> | null; previous_values: Record<Trend, number> | null}[]
  }
  detail: (Person & Record<'inputs' | 'outputs' | 'reads' | 'writes', number> & {status: string; created_at: string}) | null
}
export interface Snapshot<T> {
  since: string
  raw_since: string | null
  partial: boolean
  as_of: string
  result: T
}
export async function getAnalytics<K extends keyof Sections>(section: K, params: Record<string, string | number | boolean>, signal: AbortSignal) {
  const { data } = await apiClient.get<Snapshot<Sections[K]>>('/admin/dashboard/user-' + section, { params, signal })
  return data
}
