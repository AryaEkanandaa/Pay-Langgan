import { describe, expect, it } from 'vitest'
import type { AdminPlatformPlan } from '../api'
import { parseRupiah, planBusinessCount, planForm, planInput, priceChange } from '../platformPlans'

const plan: AdminPlatformPlan = {
  id: 'p1', code: 'paylanggan_monthly', name: 'PayLanggan Bulanan', monthly_price: 300000, trial_days: 7,
  landing_features: ['A', 'B'], is_default: true, active: true, sort_order: 0,
  pending_price: null, pending_price_effective_at: null, created_at: '', updated_at: '',
  businesses: { trialing: 2, active: 5, past_due: 1, inactive: 3, cancelled: 4 },
}

describe('platformPlans', () => {
  it('edits the scheduled price when there is one', () => {
    expect(planForm(plan).price).toBe('300000')
    expect(planForm({ ...plan, pending_price: 350000 }).price).toBe('350000')
    expect(planForm(plan).features).toBe('A\nB')
  })

  it('parses rupiah text', () => {
    expect(parseRupiah('Rp 350.000')).toBe(350000)
    expect(Number.isNaN(parseRupiah('abc'))).toBe(true)
  })

  it('validates the form like the server', () => {
    const form = planForm(plan)
    expect(planInput(form).input).toEqual({ name: 'PayLanggan Bulanan', monthly_price: 300000, trial_days: 7, landing_features: ['A', 'B'], active: true })
    expect(planInput({ ...form, name: '  ' }).error).toMatch(/Nama/)
    expect(planInput({ ...form, price: '300500' }).error).toMatch(/kelipatan/)
    expect(planInput({ ...form, price: '5000' }).error).toMatch(/Harga/)
    expect(planInput({ ...form, trialDays: '61' }).error).toMatch(/Masa coba/)
    expect(planInput({ ...form, trialDays: '-1' }).error).toMatch(/Masa coba/)
    expect(planInput({ ...form, features: Array.from({ length: 13 }, (_, i) => `x${i}`).join('\n') }).error).toMatch(/maksimal 12/)
    expect(planInput({ ...form, features: '  a   b \n\n c ' }).input?.landing_features).toEqual(['a b', 'c'])
  })

  it('tells what saving does to the price', () => {
    expect(priceChange(plan, 300000)).toBe('none')
    expect(priceChange(plan, 350000)).toBe('schedule')
    expect(priceChange({ ...plan, pending_price: 350000 }, 350000)).toBe('none')
    expect(priceChange({ ...plan, pending_price: 350000 }, 300000)).toBe('cancel_schedule')
    expect(priceChange({ ...plan, pending_price: 350000 }, 400000)).toBe('schedule')
  })

  it('counts businesses told about a price change', () => {
    expect(planBusinessCount(plan)).toBe(12)
  })
})
