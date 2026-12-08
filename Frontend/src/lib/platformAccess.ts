import type { PlatformPlan, PlatformSubscription, PlatformSubscriptionStatus } from './api'
import type { StampTone } from '../components/ui/StatusStamp'
import { formatCurrency } from './format'

const DAY = 24 * 60 * 60 * 1000

/** Whole days left until at, rounded up (0 once it has passed). */
export function daysLeft(at: string | null | undefined, now = new Date()): number {
  if (!at) return 0
  const ms = new Date(at).getTime() - now.getTime()
  return ms <= 0 ? 0 : Math.ceil(ms / DAY)
}

/**
 * Where the business stands with PayLanggan:
 * - trial: the free trial runs (daysLeft until it ends);
 * - grace: the trial or paid period ended and the invoice is unpaid, full
 *   access continues until the grace period ends;
 * - inactive: read-only until the business pays;
 * - ok: nothing to say.
 */
export type PlatformAccess =
  | { kind: 'trial'; daysLeft: number; endsAt: string }
  | { kind: 'grace'; daysLeft: number; endsAt: string }
  | { kind: 'inactive' }
  | { kind: 'ok' }

export function platformAccess(subscription: Pick<PlatformSubscription, 'status' | 'trial_ends_at' | 'grace_ends_at'> | null, now = new Date()): PlatformAccess {
  if (!subscription) return { kind: 'ok' }
  if (subscription.status === 'inactive') return { kind: 'inactive' }
  if (subscription.status === 'trialing' && subscription.trial_ends_at) {
    return { kind: 'trial', daysLeft: daysLeft(subscription.trial_ends_at, now), endsAt: subscription.trial_ends_at }
  }
  if (subscription.status === 'past_due' && subscription.grace_ends_at) {
    return { kind: 'grace', daysLeft: daysLeft(subscription.grace_ends_at, now), endsAt: subscription.grace_ends_at }
  }
  return { kind: 'ok' }
}

/** True when the dashboard is read-only. */
export function isReadOnly(access: PlatformAccess): boolean {
  return access.kind === 'inactive'
}

export interface AccessBanner {
  tone: 'info' | 'warning' | 'danger'
  text: string
  action: string
}

/** The dashboard banner for an access state, or null when there is none. */
export function accessBanner(access: PlatformAccess, isAdmin: boolean): AccessBanner | null {
  const askAdmin = 'Minta admin bisnis Anda untuk membayar.'
  switch (access.kind) {
    case 'trial': {
      const left = access.daysLeft <= 1 ? 'berakhir hari ini' : `tersisa ${access.daysLeft} hari`
      return { tone: 'info', text: `Masa coba PayLanggan ${left}. Semua fitur terbuka selama masa coba.${isAdmin ? '' : ` ${askAdmin}`}`, action: 'Bayar sekarang' }
    }
    case 'grace': {
      const left = access.daysLeft <= 1 ? 'besok' : `dalam ${access.daysLeft} hari`
      return { tone: 'warning', text: `Tagihan PayLanggan belum dibayar. Akun menjadi tidak aktif ${left}.${isAdmin ? '' : ` ${askAdmin}`}`, action: 'Bayar tagihan' }
    }
    case 'inactive':
      return { tone: 'danger', text: `Akun tidak aktif, data hanya bisa dilihat.${isAdmin ? ' Bayar langganan PayLanggan untuk mengaktifkannya lagi.' : ` ${askAdmin}`}`, action: 'Bayar sekarang' }
    default:
      return null
  }
}

const statusLabels: Record<PlatformSubscriptionStatus, [string, StampTone]> = {
  not_subscribed: ['Belum berlangganan', 'muted'],
  pending: ['Menunggu pembayaran', 'waiting'],
  trialing: ['Masa coba', 'info'],
  active: ['Aktif', 'paid'],
  past_due: ['Masa tenggang', 'waiting'],
  inactive: ['Tidak aktif', 'void'],
  cancelled: ['Dibatalkan', 'muted'],
}

/** Label and stamp tone of a PayLanggan subscription status. */
export function platformStatusLabel(status: PlatformSubscriptionStatus | string | null | undefined): [string, StampTone] {
  return statusLabels[(status ?? 'not_subscribed') as PlatformSubscriptionStatus] ?? [String(status), 'muted']
}

/**
 * The sentence about a scheduled price change, or null. Dates are shown the
 * Indonesian way ("8 Januari 2027").
 */
export function scheduledPriceNote(plan: Pick<PlatformPlan, 'amount' | 'pending_price' | 'pending_price_effective_at'> | null): string | null {
  if (!plan?.pending_price || !plan.pending_price_effective_at) return null
  const date = new Date(plan.pending_price_effective_at).toLocaleDateString('id-ID', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'Asia/Jakarta' })
  return `Mulai ${date}, harga berubah dari ${formatCurrency(plan.amount)} menjadi ${formatCurrency(plan.pending_price)} per bulan.`
}

/** The date a scheduled price starts, 30 days after saving. */
export function scheduledPriceDate(savedAt: Date): Date {
  return new Date(savedAt.getTime() + 30 * DAY)
}
