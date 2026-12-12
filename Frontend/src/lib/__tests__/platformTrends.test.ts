import { describe, expect, it } from 'vitest'
import type { PlatformTrendStats } from '../api'
import { completeTrendSeries, previousTrendSeries, trendChange, trendTotal } from '../platformTrends'

describe('completeTrendSeries', () => {
  it('fills missing daily buckets with zero points', () => {
    const stats = { from: '2026-12-01', to: '2026-12-03', granularity: 'day', series: [{ date: '2026-12-02', revenue: 500, new_businesses: 1 }] }
    expect(completeTrendSeries(stats)).toEqual([
      { date: '2026-12-01', revenue: 0, new_businesses: 0 },
      { date: '2026-12-02', revenue: 500, new_businesses: 1 },
      { date: '2026-12-03', revenue: 0, new_businesses: 0 },
    ])
  })

  it('walks month buckets by the first of each month', () => {
    const stats = { from: '2026-10-01', to: '2026-12-15', granularity: 'month', series: [{ date: '2026-11-01', revenue: 200, new_businesses: 2 }] }
    expect(completeTrendSeries(stats).map(point => point.date)).toEqual(['2026-10-01', '2026-11-01', '2026-12-01'])
  })

  it('aligns weekly buckets to Monday', () => {
    // 2026-12-10 is a Thursday; its bucket starts Monday 2026-12-07.
    const stats = { from: '2026-12-10', to: '2026-12-16', granularity: 'week', series: [] }
    expect(completeTrendSeries(stats).map(point => point.date)).toEqual(['2026-12-07', '2026-12-14'])
  })
})

const withComparison: PlatformTrendStats = {
  from: '2026-12-02', to: '2026-12-02', timezone: 'UTC', granularity: 'day',
  series: [{ date: '2026-12-02', revenue: 500, new_businesses: 3 }],
  comparison: {
    previous_from: '2026-12-01', previous_to: '2026-12-01',
    current: { revenue: 500, new_businesses: 3 },
    previous: { revenue: 400, new_businesses: 0 },
    change: { revenue: 25, new_businesses: null },
    previous_series: [{ date: '2026-12-01', revenue: 400, new_businesses: 0 }],
  },
}

describe('trend totals and comparison', () => {
  it('sums a key across the series', () => {
    expect(trendTotal(completeTrendSeries(withComparison), 'revenue')).toBe(500)
    expect(trendTotal(completeTrendSeries(withComparison), 'new_businesses')).toBe(3)
  })

  it('reads the change for a key, null when no previous value', () => {
    expect(trendChange(withComparison, 'revenue')).toBe(25)
    expect(trendChange(withComparison, 'new_businesses')).toBeNull()
    expect(trendChange(null, 'revenue')).toBeNull()
  })

  it('builds the previous series aligned to the same length', () => {
    expect(previousTrendSeries(withComparison)).toEqual([{ date: '2026-12-01', revenue: 400, new_businesses: 0 }])
    expect(previousTrendSeries({ ...withComparison, comparison: undefined })).toEqual([])
  })
})
