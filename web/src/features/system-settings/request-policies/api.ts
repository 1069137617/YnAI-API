import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

export type PolicyConfig = {
  options: Record<string, string>
}
export type PolicyDecision = { action: string; reason: string; source: string }
export type PolicyEvent = {
  attempt: number
  channel_id?: number
  group?: string
  rule?: string
  status?: number
  error_code?: string
  error_source?: string
  elapsed_ms: number
  decision: PolicyDecision
  health?: string
}
type Response<T> = { success: boolean; message?: string; data: T }
export type ChannelAnomalyStat = {
  channel_id: number
  channel_name: string
  kind: string
  count: number
  last_at: number
  sample_body: string
  sample_at: number
}
export async function getChannelAnomalyStats(days = 7) {
  const response = await api.get<Response<ChannelAnomalyStat[]>>(
    '/api/log/channel_anomaly_stats',
    { params: { days } }
  )
  return requireServerSuccess(response.data).data
}
export async function getPolicyConfig() {
  const response = await api.get<Response<PolicyConfig>>(
    '/api/option/request_policy'
  )
  return requireServerSuccess(response.data).data
}
export async function savePolicyConfig(options: Record<string, string>) {
  const response = await api.patch<Response<PolicyConfig>>(
    '/api/option/request_policy',
    { options }
  )
  return requireServerSuccess(response.data).data
}
