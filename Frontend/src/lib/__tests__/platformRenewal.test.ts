import { describe, expect, it } from 'vitest'
import type { PlatformSubscription } from '../api'
import { renewalState, shortDate } from '../platformRenewal'

const now = new Date('2026-12-03T10:00:00Z')
const base: PlatformSubscription = {
  business_id: 'b', status: 'active', paid_through: '2027-01-03T10:00:00Z', next_billing_date: '2027-01-03T10:00:00Z',
  auto_renew: true, consent_at: '2026-12-03T10:00:00Z', checkout_available: false, legacy_checkout_active: false, can_resume_renewal: false,
}

describe('renewalState', () => {
  it('reports renewing and not-subscribed states', () => {
    expect(renewalState(null, now)).toBe('none')
    expect(renewalState(base, now)).toBe('renewing')
    expect(renewalState({ ...base, auto_renew: false, status: 'pending' }, now)).toBe('none')
  })

  it('keeps a cancelled subscription running until its paid period ends', () => {
    const cancelled = { ...base, status: 'cancelled' as const, auto_renew: false, can_resume_renewal: true }
    expect(renewalState(cancelled, now)).toBe('not_renewing')
    expect(renewalState({ ...cancelled, paid_through: '2026-12-03T09:59:59Z' }, now)).toBe('ended')
    expect(renewalState({ ...cancelled, paid_through: null }, now)).toBe('ended')
  })
})

describe('shortDate', () => {
  it('formats the end date briefly', () => {
    expect(shortDate('2027-01-03T10:00:00Z')).toMatch(/^3 Jan 2027$/)
    expect(shortDate(null)).toBe('—')
  })
})
