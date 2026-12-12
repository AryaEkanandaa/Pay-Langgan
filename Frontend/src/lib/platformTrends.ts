import type { PlatformTrendKey, PlatformTrendPoint, PlatformTrendStats } from './api'
import { addDays, addMonths } from './dashboardPeriod'

const zeroPoint = (date: string): PlatformTrendPoint => ({ date, revenue: 0, new_businesses: 0 })

/** Fills the gaps in a trend series so every bucket in the range is present. */
export function completeTrendSeries(stats: Pick<PlatformTrendStats, 'from' | 'to' | 'granularity' | 'series'>): PlatformTrendPoint[] {
  let date = stats.granularity === 'month' ? `${stats.from.slice(0, 7)}-01` : stats.from
  if (stats.granularity === 'week') date = addDays(date, -((new Date(`${date}T12:00:00Z`).getUTCDay() + 6) % 7))
  const values = new Map(stats.series.map(point => [point.date, point]))
  const result: PlatformTrendPoint[] = []
  while (date <= stats.to) {
    result.push(values.get(date) ?? zeroPoint(date))
    date = stats.granularity === 'month' ? addMonths(date, 1) : addDays(date, stats.granularity === 'week' ? 7 : 1)
  }
  return result
}

/** The previous period as a complete series, aligned bucket by bucket with the current one. */
export function previousTrendSeries(stats: PlatformTrendStats): PlatformTrendPoint[] {
  const comparison = stats.comparison
  if (!comparison) return []
  return completeTrendSeries({ ...stats, from: comparison.previous_from, to: comparison.previous_to, series: comparison.previous_series })
}

export function trendTotal(points: PlatformTrendPoint[], key: PlatformTrendKey): number {
  return points.reduce((sum, point) => sum + point[key], 0)
}

export function trendChange(stats: PlatformTrendStats | null, key: PlatformTrendKey): number | null {
  return stats?.comparison ? stats.comparison.change[key] ?? null : null
}
