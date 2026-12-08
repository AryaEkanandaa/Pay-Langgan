import type { StampTone } from '../components/ui/StatusStamp'
import type {
  AdminActivityEntry,
  AdminAttentionKind,
  AdminBusiness,
  AdminPlatformInvoice,
  BusinessStatus,
  PlatformSubscriptionStatus,
} from './api'
import { formatCurrency } from './format'

type Stamp = { tone: StampTone; label: string }

export const platformStatusStamps: Record<PlatformSubscriptionStatus, Stamp> = {
  active: { tone: 'paid', label: 'Aktif' },
  past_due: { tone: 'void', label: 'Menunggak' },
  pending: { tone: 'waiting', label: 'Menunggu bayar' },
  trialing: { tone: 'info', label: 'Masa coba' },
  inactive: { tone: 'void', label: 'Tidak aktif' },
  cancelled: { tone: 'muted', label: 'Berhenti' },
  not_subscribed: { tone: 'muted', label: 'Belum berlangganan' },
}

export const businessStatusStamps: Record<BusinessStatus, Stamp> = {
  active: { tone: 'paid', label: 'Aktif' },
  suspended: { tone: 'void', label: 'Ditangguhkan' },
}

export const platformStatusFilters: Array<{ value: PlatformSubscriptionStatus; label: string }> = [
  { value: 'active', label: 'Langganan aktif' },
  { value: 'trialing', label: 'Masa coba' },
  { value: 'past_due', label: 'Menunggak' },
  { value: 'inactive', label: 'Tidak aktif' },
  { value: 'pending', label: 'Menunggu bayar' },
  { value: 'cancelled', label: 'Berhenti' },
  { value: 'not_subscribed', label: 'Belum berlangganan' },
]

/**
 * One status for a business row: suspension wins, then what it owes
 * PayLanggan. "Aktif" means it can use PayLanggan and has paid.
 */
export function businessStanding(business: Pick<AdminBusiness, 'status' | 'platform_status'>): Stamp {
  if (business.status === 'suspended') return businessStatusStamps.suspended
  return platformStatusStamps[business.platform_status] ?? { tone: 'muted', label: business.platform_status }
}

export const SUSPEND_REASON_MIN = 5
export const SUSPEND_REASON_MAX = 500

/** The error for a suspension reason, or null when it is fine. */
export function suspendReasonError(reason: string): string | null {
  const length = [...reason.trim()].length
  if (length < SUSPEND_REASON_MIN) return `Tulis alasan minimal ${SUSPEND_REASON_MIN} karakter. Alasan ini dicatat di log aktivitas.`
  if (length > SUSPEND_REASON_MAX) return `Alasan maksimal ${SUSPEND_REASON_MAX} karakter.`
  return null
}

export function platformInvoiceStamp(invoice: Pick<AdminPlatformInvoice, 'status' | 'overdue'>): Stamp {
  if (invoice.status === 'paid') return { tone: 'paid', label: 'Lunas' }
  if (invoice.overdue) return { tone: 'void', label: 'Terlambat' }
  return { tone: 'waiting', label: 'Menunggu bayar' }
}

export function chargeStamp(status: string): Stamp {
  switch (status) {
    case 'succeeded':
    case 'completed':
      return { tone: 'paid', label: 'Berhasil' }
    case 'failed':
      return { tone: 'void', label: 'Gagal' }
    case 'expired':
      return { tone: 'muted', label: 'Kedaluwarsa' }
    case 'review_required':
      return { tone: 'waiting', label: 'Perlu ditinjau' }
    case 'active':
      return { tone: 'info', label: 'Link aktif' }
    default:
      return { tone: 'waiting', label: 'Diproses' }
  }
}

export const attentionLabels: Record<AdminAttentionKind, string> = {
  past_due: 'Menunggak',
  charge_review: 'Autopay perlu ditinjau',
  checkout_failed: 'Checkout bermasalah',
  invoice_stuck: 'Tagihan tertahan',
}

const months = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']

/** "2026-12" → "Des 2026". */
export function monthLabel(month: string) {
  const [year, index] = month.split('-').map(Number)
  return months[index - 1] ? `${months[index - 1]} ${year}` : month
}

/** "1 Des 2026 – 1 Jan 2027" for a platform billing period. */
export function periodLabel(start: string, end: string) {
  const format = (value: string) => new Date(value).toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })
  return `${format(start)} – ${format(end)}`
}

function text(value: unknown) {
  return typeof value === 'string' && value.trim() ? value.trim() : ''
}

/** What a Super Admin did, as the rest of a sentence. */
export function platformActivityDescription(entry: AdminActivityEntry) {
  const next = entry.new_value ?? {}
  const prev = entry.old_value ?? {}
  const business = entry.business_name ? ` ${entry.business_name}` : ''
  const note = text(next.note)
  const withNote = (sentence: string) => (note ? `${sentence} (${note})` : sentence)
  switch (entry.action) {
    case 'suspend_business':
      return `menangguhkan bisnis${business}${text(next.reason) ? `: ${text(next.reason)}` : ''}`
    case 'reactivate_business':
      return `mengaktifkan kembali bisnis${business}`
    case 'mark_platform_invoice_paid': {
      const amount = typeof next.amount === 'number' ? ` ${formatCurrency(next.amount)}` : ''
      return withNote(`menandai tagihan PayLanggan${amount} milik${business || ' sebuah bisnis'} lunas`)
    }
    case 'extend_platform_subscription': {
      const months = typeof next.months === 'number' ? `${next.months} bulan` : ''
      return withNote(`memperpanjang langganan${business}${months ? ` ${months}` : ''}`)
    }
    case 'resolve_platform_charge':
      return withNote(`menandai autopay${business} ${next.status === 'succeeded' ? 'berhasil' : 'gagal'}`)
    case 'platform_duplicate_payment': {
      const amount = typeof next.amount === 'number' ? ` ${formatCurrency(next.amount)}` : ''
      return `mencatat pembayaran checkout ganda${amount} dari${business || ' sebuah bisnis'} untuk tagihan yang sudah lunas`
    }
    case 'update_platform_plan': {
      const name = text(next.name) || text(prev.name)
      const price = typeof next.pending_price === 'number' && next.pending_price !== prev.pending_price
        ? `, harga baru ${formatCurrency(next.pending_price)} berlaku ${typeof next.pending_price_effective_at === 'string' ? new Date(next.pending_price_effective_at).toLocaleDateString('id-ID', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'Asia/Jakarta' }) : '30 hari lagi'}`
        : typeof prev.pending_price === 'number' && next.pending_price === undefined ? ', membatalkan perubahan harga' : ''
      return `mengubah paket PayLanggan${name ? ` ${name}` : ''}${price}`
    }
    case 'update_platform_invoice_settings':
      return 'mengubah tampilan invoice PayLanggan'
    case 'update_platform_logo':
      return 'mengunggah logo invoice PayLanggan'
    case 'remove_platform_logo':
      return 'menghapus logo invoice PayLanggan'
    case 'update_platform_gateway': {
      const mode = next.environment === 'production' ? 'production' : 'sandbox'
      const hint = text(next.key_hint)
      return `mengganti kunci Xendit PayLanggan (mode ${mode}${hint ? `, berakhiran ${hint}` : ''})`
    }
    case 'remove_platform_gateway':
      return 'menghapus kunci Xendit PayLanggan dari konsol'
    case 'create_super_admin':
      return `menambahkan super admin ${text(next.name) || text(next.email)}`.trim()
    case 'deactivate_super_admin':
      return `menonaktifkan super admin ${text(prev.name) || text(prev.email)}`.trim()
    default:
      return `melakukan aksi ${entry.action.replaceAll('_', ' ')}`
  }
}

// Detail note for a business's PayLanggan plan. "auto_renew" only means another
// invoice will be issued; the card is debited only when "auto_debit" is true.
export function platformRenewalNote(
  business: { paid_through: string | null; auto_renew: boolean; auto_debit: boolean },
  formatDate: (value: string) => string,
): string {
  if (!business.paid_through) return 'Belum pernah dibayar'
  const renewal = business.auto_debit
    ? 'didebit otomatis dari kartu'
    : business.auto_renew ? 'tagihan berikutnya dibayar manual' : 'tidak diperpanjang'
  return `Aktif sampai ${formatDate(business.paid_through)}, ${renewal}`
}
