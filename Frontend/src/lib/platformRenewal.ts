import type { PlatformSubscription } from './api'

export type RenewalState = 'none' | 'renewing' | 'not_renewing' | 'ended'

/**
 * Where auto-renewal stands for the subscription card:
 * - not_renewing: cancelled, but the paid period still runs.
 * - ended: cancelled and the paid period is over; only a new payment helps.
 */
export function renewalState(subscription: PlatformSubscription | null, now = new Date()): RenewalState {
  if (!subscription) return 'none'
  if (subscription.status === 'cancelled') {
    const end = subscription.paid_through ? new Date(subscription.paid_through) : null
    return end && end.getTime() > now.getTime() ? 'not_renewing' : 'ended'
  }
  return subscription.auto_renew ? 'renewing' : 'none'
}

/** "3 Jan 2027" */
export function shortDate(value: string | null | undefined) {
  return value ? new Date(value).toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' }) : '—'
}
