import type { DashboardRangeComparison, DashboardRangePoint, DashboardRangeStats, DashboardTotalKey } from './api'
import { completeSeries } from './dashboardPeriod'

export type ChangeTone = 'good' | 'bad' | 'neutral' | 'none'

const percent = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 1 })

/** Metrics where going down is good; their colors are reversed. */
export const lowerIsBetter: ReadonlySet<DashboardTotalKey> = new Set(['cancelled_subscriptions', 'payments_failed', 'autopay_failed'])

export function changeOf(comparison: DashboardRangeComparison | undefined, key: DashboardTotalKey) {
  return comparison ? comparison.change[key] ?? null : null
}

/** "+12% dari periode sebelumnya", or "Belum ada pembanding" when there is no previous value. */
export function changeText(change: number | null) {
  if (change === null || !Number.isFinite(change)) return 'Belum ada pembanding'
  const sign = change > 0 ? '+' : change < 0 ? '−' : ''
  return `${sign}${percent.format(Math.abs(change))}% dari periode sebelumnya`
}

export function changeTone(change: number | null, inverse = false): ChangeTone {
  if (change === null || !Number.isFinite(change)) return 'none'
  if (change === 0) return 'neutral'
  return (change > 0) !== inverse ? 'good' : 'bad'
}

/** The previous period as a complete series, aligned bucket by bucket with the current one. */
export function previousSeries(stats: DashboardRangeStats): DashboardRangePoint[] {
  const comparison = stats.comparison
  if (!comparison) return []
  return completeSeries({ ...stats, from: comparison.previous_from, to: comparison.previous_to, series: comparison.previous_series })
}
