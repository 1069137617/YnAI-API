/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
export type PerformanceSummary = {
  avg_ttft_ms?: number
  avg_latency_ms: number
  success_rate: number
  avg_tps: number
}

export type PerformanceSeriesPoint = {
  ts: number
  avg_ttft_ms: number
  avg_latency_ms: number
  success_rate: number
  avg_tps: number
}

export type PerformanceGroup = {
  group: string
  avg_ttft_ms: number
  avg_latency_ms: number
  success_rate: number
  avg_tps: number
  series: PerformanceSeriesPoint[]
}

export type PerformanceMetricsData = {
  success: boolean
  message?: string
  data: {
    summary?: PerformanceSummary | null
    series?: PerformanceSeriesPoint[]
    window_start?: number
    window_end?: number
    model_name: string
    series_schema?: string
    groups: PerformanceGroup[]
  }
}

export type SuccessRatePoint = { ts: number; success_rate: number }

export type PerfModelSummary = {
  model_name: string
  avg_ttft_ms?: number
  avg_latency_ms: number
  success_rate: number
  avg_tps: number
  /**
   * 最近一小时该模型所有分组的平均首字延迟（毫秒）与参与平均的样本数；
   * 样本数为 0 时前端回退到窗口平均。
   */
  recent_ttft_ms?: number
  recent_ttft_count?: number
  recent_success_series?: SuccessRatePoint[]
  request_count?: number
}

export type PerfSummaryAllData = {
  success: boolean
  message?: string
  data: {
    summary?: PerformanceSummary | null
    window_start?: number
    window_end?: number
    models: PerfModelSummary[]
    recent_success_series?: Record<string, SuccessRatePoint[]>
  }
}

export type PerfCacheHitPoint = {
  ts: number
  hit_rate: number
  hit_tokens: number
  input_tokens: number
  carried: boolean
}

export type PerfCacheHitData = {
  success: boolean
  message?: string
  data: {
    model_name: string
    bucket_seconds: number
    has_data: boolean
    avg_hit_rate: number
    hit_tokens: number
    input_tokens: number
    series: PerfCacheHitPoint[]
  }
}

/** 单个模型在统计窗口内的缓存命中汇总。 */
export type PerfCacheHitModelStat = {
  model_name: string
  hit_rate: number
  hit_tokens: number
  input_tokens: number
}

export type PerfCacheHitModelsData = {
  success: boolean
  message?: string
  data: {
    hours: number
    models: PerfCacheHitModelStat[]
  }
}
