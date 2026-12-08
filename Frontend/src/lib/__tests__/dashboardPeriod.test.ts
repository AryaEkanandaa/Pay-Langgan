import { describe, expect, it } from 'vitest'
import type { DashboardRangeStats } from '../api'
import { addDays, addMonths, businessToday, completeSeries, periodDays, periodError, periodFor, periodLabel } from '../dashboardPeriod'

describe('dashboard period dates', () => {
  it('takes today from the business time zone', () => {
    const lateUTC = new Date('2026-12-08T20:00:00Z')
    expect(businessToday('UTC', lateUTC)).toBe('2026-12-08')
    expect(businessToday('Asia/Makassar', lateUTC)).toBe('2026-12-09')
    expect(businessToday('America/Los_Angeles', new Date('2026-12-08T03:00:00Z'))).toBe('2026-12-07')
  })

  it('adds days across months and years', () => {
    expect(addDays('2026-12-30', 3)).toBe('2027-01-02')
    expect(addDays('2026-03-01', -1)).toBe('2026-02-28')
    expect(addDays('2028-03-01', -1)).toBe('2028-02-29')
  })

  it('clamps to the end of a shorter month', () => {
    expect(addMonths('2026-01-31', 1)).toBe('2026-02-28')
    expect(addMonths('2028-01-31', 1)).toBe('2028-02-29')
    expect(addMonths('2026-03-31', -1)).toBe('2026-02-28')
    expect(addMonths('2026-12-15', 2)).toBe('2027-02-15')
  })

  it('builds each preset range ending today', () => {
    expect(periodFor('harian', '2026-12-08')).toEqual({ from: '2026-11-09', to: '2026-12-08' })
    expect(periodDays(periodFor('harian', '2026-12-08'))).toBe(30)
    expect(periodFor('3b', '2026-12-08')).toEqual({ from: '2026-09-09', to: '2026-12-08' })
    expect(periodFor('12b', '2026-12-08')).toEqual({ from: '2025-12-09', to: '2026-12-08' })
  })

  it('labels a period in Indonesian', () => {
    expect(periodLabel({ from: '2026-11-09', to: '2026-12-08' })).toBe('9 Nov 2026 – 8 Des 2026')
  })
})

describe('periodError', () => {
  const today = '2026-12-08'
  it('accepts a valid period', () => {
    expect(periodError({ from: '2026-11-01', to: today }, today)).toBeNull()
    expect(periodError({ from: '2024-12-08', to: today }, today)).toBeNull()
  })

  it('rejects empty, malformed and impossible dates', () => {
    expect(periodError({ from: '', to: today }, today)).toBe('Isi tanggal Dari dan Sampai yang valid.')
    expect(periodError({ from: '2026/11/01', to: today }, today)).toBe('Isi tanggal Dari dan Sampai yang valid.')
    expect(periodError({ from: '2026-02-30', to: today }, today)).toBe('Isi tanggal Dari dan Sampai yang valid.')
  })

  it('rejects a reversed, future or too long period', () => {
    expect(periodError({ from: '2026-12-08', to: '2026-12-01' }, today)).toBe('Tanggal Dari tidak boleh setelah Sampai.')
    expect(periodError({ from: '2026-12-01', to: '2026-12-09' }, today)).toBe('Tanggal tidak boleh di masa depan.')
    expect(periodError({ from: '2024-12-07', to: today }, today)).toBe('Rentang maksimum 24 bulan.')
  })
})

describe('completeSeries', () => {
  const stats = (granularity: DashboardRangeStats['granularity'], from: string, to: string, dates: string[]): DashboardRangeStats => ({
    from, to, timezone: 'Asia/Makassar', granularity, revenue_by_plan: [],
    series: dates.map((date) => ({ date, revenue: 1000, new_subscriptions: 1, cancelled_subscriptions: 0, payments_succeeded: 1, payments_failed: 0, autopay_succeeded: 0, autopay_failed: 0 })),
  })

  it('fills missing days with zeros and keeps existing points', () => {
    const series = completeSeries(stats('day', '2026-12-01', '2026-12-04', ['2026-12-02']))
    expect(series.map((point) => point.date)).toEqual(['2026-12-01', '2026-12-02', '2026-12-03', '2026-12-04'])
    expect(series[0].revenue).toBe(0)
    expect(series[1].revenue).toBe(1000)
  })

  it('starts weeks on Monday', () => {
    // 2026-12-03 is a Thursday; its week starts on Monday 2026-11-30.
    const series = completeSeries(stats('week', '2026-12-03', '2026-12-20', []))
    expect(series.map((point) => point.date)).toEqual(['2026-11-30', '2026-12-07', '2026-12-14'])
  })

  it('steps by month from the first of the month', () => {
    const series = completeSeries(stats('month', '2026-10-15', '2026-12-08', ['2026-11-01']))
    expect(series.map((point) => point.date)).toEqual(['2026-10-01', '2026-11-01', '2026-12-01'])
    expect(series[1].new_subscriptions).toBe(1)
  })
})
