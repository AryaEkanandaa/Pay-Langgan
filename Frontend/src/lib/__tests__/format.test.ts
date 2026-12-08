import { describe, expect, it } from 'vitest'
import { billingCycleLabel, formatCurrency, formatDate } from '../format'

describe('format', () => {
  it('writes rupiah without decimals', () => {
    expect(formatCurrency(249000)).toMatch(/^Rp\s?249\.000$/)
    expect(formatCurrency(0)).toMatch(/^Rp\s?0$/)
    expect(formatCurrency(1234.6)).toMatch(/^Rp\s?1\.235$/)
  })

  it('shows a dash for an empty date', () => {
    expect(formatDate(null)).toBe('—')
    expect(formatDate(undefined)).toBe('—')
    expect(formatDate('')).toBe('—')
  })

  it('writes a date in Indonesian, with the time only when asked', () => {
    const value = '2026-12-07T12:00:00Z'
    expect(formatDate(value)).toMatch(/^\d{1,2} Des 2026$/)
    expect(formatDate(value, true)).toMatch(/^\d{1,2} Des 2026,? \d{2}\.\d{2}$/)
  })

  it('names every billing cycle', () => {
    expect(billingCycleLabel.monthly).toBe('Bulanan')
    expect(billingCycleLabel.yearly).toBe('Tahunan')
  })
})
