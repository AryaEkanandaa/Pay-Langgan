import { describe, expect, it } from 'vitest'
import type { PlatformSubscription } from '../api'
import { autoRenewConsentText, needsPlatformPayment, platformCheckoutStep, platformCheckoutView, platformConsentRequired } from '../platformCheckout'

const now = new Date('2026-12-07T10:00:00Z')
const active: PlatformSubscription = {
  business_id: 'b', status: 'active', paid_through: '2027-01-07T10:00:00Z', next_billing_date: '2027-01-07T10:00:00Z',
  auto_renew: true, consent_at: '2026-12-07T10:00:00Z', checkout_available: false, legacy_checkout_active: false, can_resume_renewal: false,
}
const state = (subscription: PlatformSubscription | null, extra: Partial<{ hasSession: boolean; verifying: boolean; paidHere: boolean }> = {}) =>
  ({ subscription, hasSession: false, verifying: false, paidHere: false, ...extra })

describe('needsPlatformPayment', () => {
  it('asks for payment when unpaid, overdue or ended', () => {
    expect(needsPlatformPayment({ ...active, status: 'not_subscribed' }, now)).toBe(true)
    expect(needsPlatformPayment({ ...active, status: 'pending' }, now)).toBe(true)
    expect(needsPlatformPayment({ ...active, status: 'past_due' }, now)).toBe(true)
    expect(needsPlatformPayment({ ...active, status: 'cancelled', auto_renew: false, paid_through: '2026-12-01T00:00:00Z' }, now)).toBe(true)
  })

  it('does not while a paid period runs', () => {
    expect(needsPlatformPayment(active, now)).toBe(false)
    expect(needsPlatformPayment({ ...active, status: 'cancelled', auto_renew: false }, now)).toBe(false)
    expect(needsPlatformPayment(null, now)).toBe(false)
  })
})

describe('platformCheckoutView', () => {
  it('shows the result of this page first', () => {
    expect(platformCheckoutView(state(active, { paidHere: true }), now)).toBe('paid')
    expect(platformCheckoutView(state({ ...active, status: 'pending' }, { verifying: true, hasSession: true }), now)).toBe('verifying')
    expect(platformCheckoutView(state({ ...active, status: 'pending' }, { hasSession: true }), now)).toBe('card')
  })

  it('says when there is nothing to pay or an old checkout must end first', () => {
    expect(platformCheckoutView(state(active), now)).toBe('not_needed')
    expect(platformCheckoutView(state({ ...active, status: 'pending', legacy_checkout_active: true }), now)).toBe('legacy')
  })

  it('reviews the package before paying or continuing an open checkout', () => {
    expect(platformCheckoutView(state({ ...active, status: 'not_subscribed' }), now)).toBe('review')
    expect(platformCheckoutView(state({ ...active, status: 'pending', checkout_available: true }), now)).toBe('review')
  })
})

describe('platformCheckoutStep', () => {
  it('maps views to the four steps', () => {
    expect(platformCheckoutStep('review', 1)).toBe(1)
    expect(platformCheckoutStep('review', 2)).toBe(2)
    expect(platformCheckoutStep('card', 1)).toBe(3)
    expect(platformCheckoutStep('verifying', 2)).toBe(3)
    expect(platformCheckoutStep('paid', 2)).toBe(4)
    expect(platformCheckoutStep('not_needed', 2)).toBe(1)
  })
})

describe('platformConsentRequired', () => {
  it('asks for consent only when a new session is opened', () => {
    expect(platformConsentRequired({ ...active, status: 'pending' })).toBe(true)
    expect(platformConsentRequired({ ...active, status: 'pending', checkout_available: true })).toBe(false)
  })
})

describe('autoRenewConsentText', () => {
  it('uses the server text when there is one', () => {
    expect(autoRenewConsentText({ amount: 300000, auto_renew_consent_text: 'Teks dari server.' })).toBe('Teks dari server.')
  })
  it('builds the sentence from the actual plan price', () => {
    const text = autoRenewConsentText({ amount: 450000, auto_renew_consent_text: '' })
    expect(text).toContain('450.000')
    expect(text).not.toContain('300.000')
  })
  it('names no price when the plan is not known', () => {
    expect(autoRenewConsentText(null)).toContain('sesuai harga paket')
  })
})
