import { describe, expect, it } from 'vitest'
import type { DashboardRangeStats } from '../api'
import { changeText, changeTone, lowerIsBetter, previousSeries } from '../dashboardCompare'

describe('period comparison', () => {
  it('writes the change and handles a missing comparison', () => {
    expect(changeText(12)).toBe('+12% dari periode sebelumnya')
    expect(changeText(-7.5)).toBe('−7,5% dari periode sebelumnya')
    expect(changeText(0)).toBe('0% dari periode sebelumnya')
    expect(changeText(null)).toBe('Belum ada pembanding')
  })

  it('reverses colors for metrics where lower is better', () => {
    expect(changeTone(12)).toBe('good')
    expect(changeTone(-3)).toBe('bad')
    expect(lowerIsBetter.has('cancelled_subscriptions')).toBe(true)
    expect(changeTone(12, true)).toBe('bad')
    expect(changeTone(-3, true)).toBe('good')
    expect(changeTone(0, true)).toBe('neutral')
    expect(changeTone(null)).toBe('none')
  })

  it('fills the previous period bucket by bucket', () => {
    const zero = { revenue: 0, new_subscriptions: 0, cancelled_subscriptions: 0, payments_succeeded: 0, payments_failed: 0, autopay_succeeded: 0, autopay_failed: 0 }
    const stats: DashboardRangeStats = {
      from: '2026-12-01', to: '2026-12-03', timezone: 'Asia/Makassar', granularity: 'day', series: [], revenue_by_plan: [],
      comparison: {
        previous_from: '2026-11-28', previous_to: '2026-11-30',
        current: { ...zero, plan_revenue: 0 }, previous: { ...zero, plan_revenue: 0 },
        change: { ...zero, plan_revenue: null, revenue: null },
        previous_series: [{ ...zero, date: '2026-11-29', revenue: 5000 }],
      },
    }
    const previous = previousSeries(stats)
    expect(previous.map(point => [point.date, point.revenue])).toEqual([['2026-11-28', 0], ['2026-11-29', 5000], ['2026-11-30', 0]])
  })
})
