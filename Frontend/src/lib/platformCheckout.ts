import type { PlatformSubscription } from './api'
import { renewalState } from './platformRenewal'

/** Step labels of the page where a business pays for PayLanggan. */
export const platformCheckoutSteps = ['Paket', 'Persetujuan', 'Kartu', 'Selesai'] as const

/** True when the business has to pay before PayLanggan is active again. */
export function needsPlatformPayment(subscription: PlatformSubscription | null, now = new Date()): boolean {
  if (!subscription) return false
  return subscription.status === 'not_subscribed' || subscription.status === 'pending' ||
    subscription.status === 'past_due' || renewalState(subscription, now) === 'ended'
}

/**
 * What the payment page shows:
 * - paid: the payment made on this page went through.
 * - not_needed: already active, nothing to pay.
 * - legacy: an old redirect checkout is still open; wait for it to end.
 * - verifying: a card was submitted and the result is not known yet.
 * - card: the card form of an open session.
 * - review: the package and consent steps before a session is opened.
 */
export type PlatformCheckoutView = 'paid' | 'not_needed' | 'legacy' | 'verifying' | 'card' | 'review'

export interface PlatformCheckoutState {
  subscription: PlatformSubscription | null
  hasSession: boolean
  verifying: boolean
  paidHere: boolean
}

export function platformCheckoutView(state: PlatformCheckoutState, now = new Date()): PlatformCheckoutView {
  if (state.paidHere) return 'paid'
  if (state.verifying) return 'verifying'
  if (state.hasSession) return 'card'
  if (state.subscription?.legacy_checkout_active) return 'legacy'
  if (!state.subscription?.checkout_available && !needsPlatformPayment(state.subscription, now)) return 'not_needed'
  return 'review'
}

/** The step the indicator marks, given the view and the step chosen during review. */
export function platformCheckoutStep(view: PlatformCheckoutView, reviewStep: 1 | 2): 1 | 2 | 3 | 4 {
  if (view === 'paid') return 4
  if (view === 'card' || view === 'verifying') return 3
  if (view === 'review') return reviewStep
  return 1
}

/**
 * A new session needs the auto-debit consent. An open session already has a
 * consent recorded when it was started, so continuing it asks for none.
 */
export function platformConsentRequired(subscription: PlatformSubscription | null): boolean {
  return !subscription?.checkout_available
}
