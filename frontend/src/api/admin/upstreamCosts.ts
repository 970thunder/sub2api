import { apiClient } from '../client'

export type Scope = 'wallet' | 'subscription' | 'admin' | 'other'
export interface CostRow {
  day: string
  scope: Scope
  host: string | null
  account_id: number
  account_name: string | null
  group_id: number | null
  group_name: string | null
  requested: string
  model: string
  rate: number
  user_rate: number
  declared_rate: number | null
  conversion: number
  source: 'snapshot' | 'fluxFlash' | 'fluxUnverified' | 'history' | 'neighbor' | 'groupPrice' | 'accountPrice' | 'recordPrice'
    | 'routeMismatch' | 'probeFailed' | 'probeUnsupported' | 'invalidDeclaration' | 'missingDeclaration'
    | 'missingHost' | 'missingPrice' | 'unsupportedMode' | 'unavailable'
  kind: 'token' | 'image' | 'search' | 'request' | 'unsupported'
  tier: string | null
  quantity: number
  unit_price: string | null
  group_price: string | null
  factor: number | null
  requests: number
  tokens: number
  fallback: number
  unchecked: number
  charged: string
  matched: string
  base: string
  original: string
  cost: string
}
export interface CostReport {
  rows: CostRow[]
  since: string | null
  as_of: string
  overflow: boolean
}

export async function getUpstreamCosts(start: string, end: string, refresh: boolean, signal: AbortSignal) {
  const { data } = await apiClient.get<CostReport>('/admin/dashboard/upstream-costs', {
    params: { start_date: start, end_date: end, refresh }, signal
  })
  return data
}
