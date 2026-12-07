import { describe, expect, it } from 'vitest'
import type { Coupon, PricingApproval } from '../api'
import {
  canApprove,
  cancelReason,
  cancelSubscriptionCopy,
  catalogApprovalBadge,
  pricingDecisionText,
  couponHasPendingChange,
  couponStatus,
  describePricingChange,
  pricingApprovalTitle,
  savedPricingNotice,
} from '../pricingApproval'

function coupon(overrides: Partial<Coupon> = {}): Coupon {
  return {
    id: 'c1', business_id: 'b1', code: 'HEMAT10', discount_type: 'percentage', discount_value: 10,
    max_usage: null, used_count: 0, expires_at: null, duration: 'once', duration_cycles: null, created_at: '2026-12-01T00:00:00Z',
    approval_status: 'approved', pending_pricing: false, ...overrides,
  }
}

function approval(overrides: Partial<PricingApproval> = {}): PricingApproval {
  return {
    id: 'a1', entity_type: 'plan', entity_id: 'p1', status: 'pending',
    change: { kind: 'update', label: 'Pro', before: { price: 150000, billing_cycle: 'monthly', trial_days: 0 }, after: { price: 99000, billing_cycle: 'monthly', trial_days: 7 } },
    requested_by: 'u1', requested_by_name: 'Ayu', decided_by: null, decided_by_name: null, decided_at: null,
    created_at: '2026-12-06T00:00:00Z', entity_name: 'Pro', ...overrides,
  }
}

describe('coupon approval status', () => {
  it('puts approval before expiry and usage', () => {
    const now = Date.parse('2026-12-06T00:00:00Z')
    expect(couponStatus(coupon({ approval_status: 'pending', expires_at: '2026-01-01T00:00:00Z' }), now)).toEqual({ label: 'Menunggu persetujuan', tone: 'waiting' })
    expect(couponStatus(coupon({ approval_status: 'rejected' }), now).label).toBe('Ditolak')
    expect(couponStatus(coupon({ expires_at: '2026-01-01T00:00:00Z' }), now).label).toBe('Kedaluwarsa')
    expect(couponStatus(coupon({ max_usage: 1, used_count: 1 }), now).label).toBe('Habis')
    expect(couponStatus(coupon(), now)).toEqual({ label: 'Aktif', tone: 'paid' })
  })

  it('shows a second badge only for a change to an approved coupon', () => {
    expect(couponHasPendingChange(coupon({ pending_pricing: true }))).toBe(true)
    expect(couponHasPendingChange(coupon({ approval_status: 'pending', pending_pricing: true }))).toBe(false)
    expect(couponHasPendingChange(coupon())).toBe(false)
  })
})

describe('pricing change rows', () => {
  it('lists only the changed fields of an update', () => {
    const rows = describePricingChange(approval())
    expect(rows.map((row) => row.label)).toEqual(['Harga', 'Masa uji coba'])
    expect(rows[0].before).toMatch(/150\.000/)
    expect(rows[0].after).toMatch(/99\.000/)
    expect(rows[1]).toMatchObject({ before: 'Tanpa uji coba', after: '7 hari' })
  })

  it('shows a discount type change through the discount value', () => {
    const rows = describePricingChange(approval({
      entity_type: 'coupon',
      change: { kind: 'update', label: 'HEMAT', before: { discount_type: 'percentage', discount_value: 10, max_usage: null, expires_at: null }, after: { discount_type: 'fixed', discount_value: 10000, max_usage: 5, expires_at: null } },
    }))
    expect(rows.map((row) => row.label)).toEqual(['Diskon', 'Kuota'])
    expect(rows[0].before).toBe('10%')
    expect(rows[1]).toMatchObject({ before: 'Tidak terbatas', after: '5' })
  })

  it('shows a duration change as one row', () => {
    const rows = describePricingChange(approval({
      entity_type: 'coupon',
      change: { kind: 'update', label: 'HEMAT', before: { discount_type: 'percentage', discount_value: 10, duration: 'forever', duration_cycles: null }, after: { discount_type: 'percentage', discount_value: 10, duration: 'repeating', duration_cycles: 3 } },
    }))
    expect(rows).toEqual([{ field: 'duration', label: 'Durasi diskon', before: 'Selamanya', after: '3 tagihan' }])
  })

  it('lists every field of a new coupon', () => {
    const rows = describePricingChange(approval({
      entity_type: 'coupon',
      change: { kind: 'create', label: 'BARU', after: { discount_type: 'percentage', discount_value: 15, max_usage: 100, expires_at: null } },
    }))
    expect(rows).toEqual([
      { field: 'discount_value', label: 'Diskon', before: '', after: '15%' },
      { field: 'max_usage', label: 'Kuota', before: '', after: '100' },
      { field: 'expires_at', label: 'Berlaku sampai', before: '', after: 'Tidak ada' },
    ])
  })
})

describe('pricing approval actions', () => {
  it('names the request and its current item', () => {
    expect(pricingApprovalTitle(approval())).toBe('Plan Pro')
    expect(pricingApprovalTitle(approval({ entity_type: 'add_on', entity_name: 'Seats' }))).toBe('Add-on Seats')
    expect(pricingApprovalTitle(approval({ entity_type: 'coupon', entity_name: null, change: { kind: 'create', label: 'LAMA', after: {} } }))).toBe('Kupon baru LAMA')
    expect(pricingApprovalTitle(approval({ entity_name: 'Basic', change: { kind: 'create', label: 'Basic', after: {} } }))).toBe('Plan baru Basic')
    expect(pricingApprovalTitle(approval({ entity_type: 'add_on', entity_name: 'Seats', change: { kind: 'create', label: 'Seats', after: {} } }))).toBe('Add-on baru Seats')
  })

  it('says what a decision on a new item does', () => {
    const fresh = approval({ entity_type: 'add_on', change: { kind: 'create', label: 'Seats', after: {} } })
    expect(pricingDecisionText(fresh, true)).toMatch(/add-on ini langsung bisa dipakai/)
    expect(pricingDecisionText(fresh, false)).toMatch(/^Add-on ini tidak akan bisa dipakai/)
    expect(pricingDecisionText(approval(), false)).toBe('Nilai sekarang tetap berlaku.')
  })

  it('badges catalog items by approval', () => {
    expect(catalogApprovalBadge({ approval_status: 'pending' })).toMatchObject({ label: 'Menunggu persetujuan', tone: 'waiting', title: expect.stringMatching(/belum bisa dipakai/) })
    expect(catalogApprovalBadge({ approval_status: 'rejected', pending_pricing: false })).toMatchObject({ label: 'Ditolak', tone: 'void' })
    expect(catalogApprovalBadge({ approval_status: 'approved', pending_pricing: true })).toMatchObject({ tone: 'waiting', title: expect.stringMatching(/harga lama tetap berlaku/) })
    expect(catalogApprovalBadge({ approval_status: 'approved' })).toBeNull()
    expect(catalogApprovalBadge({})).toBeNull()
  })

  it('lists every field of a new plan', () => {
    const rows = describePricingChange(approval({ change: { kind: 'create', label: 'Basic', after: { price: 50000, billing_cycle: 'monthly', trial_days: 7 } } }))
    expect(rows.map((row) => [row.label, row.before, row.after])).toEqual([
      ['Harga', '', expect.stringContaining('50.000')],
      ['Siklus tagihan', '', expect.any(String)],
      ['Masa uji coba', '', '7 hari'],
    ])
  })

  it('approves only open requests whose item still exists', () => {
    expect(canApprove(approval())).toBe(true)
    expect(canApprove(approval({ entity_name: null }))).toBe(false)
    expect(canApprove(approval({ status: 'approved' }))).toBe(false)
  })

  it('tells sales what happens after saving', () => {
    expect(savedPricingNotice({ approval_status: 'pending' })).toMatch(/menunggu persetujuan admin/)
    expect(savedPricingNotice({ pending_pricing: true })).toMatch(/Harga lama tetap berlaku/)
    expect(savedPricingNotice({ pending_pricing: false, approval_status: 'approved' })).toBeNull()
    expect(savedPricingNotice(null)).toBeNull()
  })
})

describe('subscription cancellation requests', () => {
  const cancel = approval({
    entity_type: 'subscription', entity_name: 'Budi · Pro',
    change: { kind: 'cancel', label: 'Budi · Pro', before: { status: 'active' }, after: { status: 'cancelled', reason: ' pindah vendor ' } },
  })

  it('names the request and its effect', () => {
    expect(pricingApprovalTitle(cancel)).toBe('Pembatalan langganan Budi · Pro')
    expect(describePricingChange(cancel)).toEqual([])
    expect(cancelReason(cancel)).toBe('pindah vendor')
    expect(cancelReason(approval())).toBe('')
    expect(pricingDecisionText(cancel, true)).toContain('dibatalkan')
    expect(pricingDecisionText(cancel, false)).toBe('Langganan tetap berjalan seperti biasa.')
  })

  it('lets sales ask and admins cancel', () => {
    expect(cancelSubscriptionCopy('sales').button).toBe('Ajukan pembatalan')
    expect(cancelSubscriptionCopy('sales').done('Budi')).toContain('dikirim ke admin')
    expect(cancelSubscriptionCopy('admin').button).toBe('Batalkan')
    expect(cancelSubscriptionCopy('admin').done('Budi')).toBe('Langganan Budi dibatalkan.')
    expect(cancelSubscriptionCopy('admin').description).toContain('Invoice yang belum dibayar ikut dibatalkan')
  })
})
