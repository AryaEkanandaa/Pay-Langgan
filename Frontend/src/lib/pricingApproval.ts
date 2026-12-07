import type { StampTone } from '../components/ui/StatusStamp'
import type { ApprovalStatus, Coupon, PricingApproval, PricingEntityType, PricingValues } from './api'
import { billingCycleLabel, formatCurrency } from './format'
import { couponDurationLabel } from './couponDuration'

/** The badge shown on an item whose money change waits for an admin. */
export const pendingApprovalLabel = 'Menunggu persetujuan'

export const entityTypeLabel: Record<PricingEntityType, string> = {
  plan: 'Plan',
  add_on: 'Add-on',
  coupon: 'Kupon',
  subscription: 'Langganan',
}

export const approvalStatusStamp: Record<ApprovalStatus, { label: string; tone: StampTone }> = {
  pending: { label: pendingApprovalLabel, tone: 'waiting' },
  approved: { label: 'Disetujui', tone: 'paid' },
  rejected: { label: 'Ditolak', tone: 'void' },
}

/**
 * The status of a coupon in the coupon list. A coupon created by sales is
 * unusable until approved, so its approval comes before expiry or usage.
 */
export function couponStatus(coupon: Coupon, now = Date.now()): { label: string; tone: StampTone } {
  if (coupon.approval_status === 'pending') return approvalStatusStamp.pending
  if (coupon.approval_status === 'rejected') return approvalStatusStamp.rejected
  if (coupon.expires_at && new Date(coupon.expires_at).getTime() < now) {
    return { label: 'Kedaluwarsa', tone: 'void' }
  }
  if (coupon.max_usage !== null && coupon.used_count >= coupon.max_usage) {
    return { label: 'Habis', tone: 'waiting' }
  }
  return { label: 'Aktif', tone: 'paid' }
}

/** Whether a coupon (approved, with a discount change waiting) needs a second badge. */
export function couponHasPendingChange(coupon: Coupon) {
  return coupon.approval_status !== 'pending' && coupon.approval_status !== 'rejected' && coupon.pending_pricing === true
}

const fieldLabels: Record<keyof PricingValues, string> = {
  price: 'Harga',
  billing_cycle: 'Siklus tagihan',
  trial_days: 'Masa uji coba',
  discount_type: 'Jenis diskon',
  discount_value: 'Diskon',
  max_usage: 'Kuota',
  expires_at: 'Berlaku sampai',
  duration: 'Durasi diskon',
  duration_cycles: 'Jumlah tagihan berdiskon',
}

// duration_cycles shows inside duration ("3 tagihan").
const fieldOrder: Array<keyof PricingValues> = ['price', 'billing_cycle', 'trial_days', 'discount_type', 'discount_value', 'duration', 'max_usage', 'expires_at']

function formatValue(field: keyof PricingValues, values: PricingValues): string {
  const value = values[field]
  switch (field) {
    case 'price':
      return formatCurrency(Number(value ?? 0))
    case 'billing_cycle':
      return billingCycleLabel[String(value)] ?? String(value ?? '')
    case 'trial_days':
      return Number(value ?? 0) === 0 ? 'Tanpa uji coba' : `${value} hari`
    case 'discount_type':
      return value === 'percentage' ? 'Persen' : 'Nominal'
    case 'discount_value':
      return values.discount_type === 'percentage' ? `${value}%` : formatCurrency(Number(value ?? 0))
    case 'max_usage':
      return value === null || value === undefined ? 'Tidak terbatas' : String(value)
    case 'expires_at':
      return value ? new Date(String(value)).toLocaleDateString('id-ID', { dateStyle: 'medium' }) : 'Tidak ada'
    case 'duration':
      return couponDurationLabel(values.duration, values.duration_cycles)
    case 'duration_cycles':
      return value === null || value === undefined ? '' : String(value)
  }
}

export interface PricingChangeRow {
  field: keyof PricingValues
  label: string
  /** Empty for a new coupon. */
  before: string
  after: string
}

/**
 * The rows an admin decides on: every changed field with its old and new
 * value, or every field of a new coupon.
 */
export function describePricingChange(approval: Pick<PricingApproval, 'change'>): PricingChangeRow[] {
  const { before, after, kind } = approval.change
  const rows: PricingChangeRow[] = []
  for (const field of fieldOrder) {
    if (!(field in after)) continue
    const next = formatValue(field, after)
    if (kind === 'create' || !before) {
      if (field === 'discount_type') continue
      rows.push({ field, label: fieldLabels[field], before: '', after: next })
      continue
    }
    const prev = formatValue(field, before)
    // A changed discount type shows in the discount value ("10%" vs "Rp 10.000").
    if (prev !== next && field !== 'discount_type') rows.push({ field, label: fieldLabels[field], before: prev, after: next })
  }
  return rows
}

/**
 * One line naming the request: "Kupon baru HEMAT10", "Plan baru Basic",
 * "Plan Pro", "Pembatalan langganan Budi · Pro".
 */
export function pricingApprovalTitle(approval: Pick<PricingApproval, 'change' | 'entity_type' | 'entity_name'>): string {
  const name = approval.entity_name ?? approval.change.label
  if (approval.change.kind === 'cancel') return `Pembatalan langganan ${name}`
  if (approval.change.kind === 'create') return `${entityTypeLabel[approval.entity_type]} baru ${name}`
  return `${entityTypeLabel[approval.entity_type]} ${name}`
}

/** What deciding a request does, for the confirmation dialog. */
export function pricingDecisionText(approval: Pick<PricingApproval, 'change' | 'entity_type'>, approve: boolean): string {
  if (approval.change.kind === 'cancel') {
    return approve
      ? 'Langganan langsung dibatalkan dan tidak ditagih lagi. Tindakan ini tidak bisa dibatalkan.'
      : 'Langganan tetap berjalan seperti biasa.'
  }
  const kind = entityTypeLabel[approval.entity_type].toLowerCase()
  if (approval.change.kind === 'create') {
    return approve
      ? `Setelah disetujui, ${kind} ini langsung bisa dipakai untuk langganan dan checkout.`
      : `${entityTypeLabel[approval.entity_type]} ini tidak akan bisa dipakai di mana pun. Sales bisa menghapusnya.`
  }
  return approve
    ? 'Nilai baru langsung berlaku untuk tagihan dan checkout berikutnya.'
    : 'Nilai sekarang tetap berlaku.'
}

/**
 * The approval badge of a catalog item: a new item from sales waiting for an
 * admin or refused by one (unusable either way), or a price change waiting
 * while the old price stays.
 */
export function catalogApprovalBadge(item: { approval_status?: ApprovalStatus; pending_pricing?: boolean }): { label: string; tone: StampTone; title: string } | null {
  if (item.approval_status === 'pending') {
    return { ...approvalStatusStamp.pending, title: 'Item baru dari sales; belum bisa dipakai sampai disetujui admin.' }
  }
  if (item.approval_status === 'rejected') {
    return { ...approvalStatusStamp.rejected, title: 'Ditolak admin; tidak bisa dipakai dan hanya bisa dihapus.' }
  }
  if (item.pending_pricing) {
    return { ...approvalStatusStamp.pending, title: 'Perubahan harga menunggu persetujuan admin; harga lama tetap berlaku.' }
  }
  return null
}

/** The reason sales gave for a cancellation request, or an empty string. */
export function cancelReason(approval: Pick<PricingApproval, 'change'>): string {
  if (approval.change.kind !== 'cancel') return ''
  return approval.change.after.reason?.trim() ?? ''
}

/** The cancel button and its dialog: sales only ask, an admin cancels. */
export function cancelSubscriptionCopy(role: string | undefined) {
  if (role === 'sales') {
    return {
      button: 'Ajukan pembatalan',
      title: 'Ajukan pembatalan langganan?',
      description: 'Admin akan menyetujui atau menolak pengajuan ini. Sampai disetujui, langganan tetap berjalan dan tetap ditagih. Setelah disetujui, invoice yang belum dibayar ikut dibatalkan.',
      confirm: 'Ajukan',
      done: (name: string) => `Pembatalan langganan ${name} dikirim ke admin untuk disetujui.`,
    }
  }
  return {
    button: 'Batalkan',
    title: 'Batalkan langganan?',
    description: 'Langganan akan dibatalkan dan tidak ditagih lagi. Invoice yang belum dibayar ikut dibatalkan, jadi tautan pembayarannya tidak bisa dipakai lagi. Tindakan ini tidak bisa dibatalkan.',
    confirm: 'Ya, batalkan',
    done: (name: string) => `Langganan ${name} dibatalkan.`,
  }
}

/** Whether an admin can approve the request: it is open and its item still exists. */
export function canApprove(approval: Pick<PricingApproval, 'status' | 'entity_name'>) {
  return approval.status === 'pending' && approval.entity_name !== null
}

/** The note shown after sales saved: what happens to the price now. */
export function savedPricingNotice(item: { pending_pricing?: boolean; approval_status?: ApprovalStatus } | null | undefined): string | null {
  if (!item) return null
  if (item.approval_status === 'pending') return 'Tersimpan dan menunggu persetujuan admin sebelum bisa dipakai.'
  if (item.pending_pricing) return 'Perubahan harga dikirim ke admin. Harga lama tetap berlaku sampai disetujui.'
  return null
}
