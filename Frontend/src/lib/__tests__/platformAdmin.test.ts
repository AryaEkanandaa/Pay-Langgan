import { describe, expect, it } from 'vitest'
import type { AdminActivityEntry } from '../api'
import {
  businessStanding,
  chargeStamp,
  monthLabel,
  platformActivityDescription,
  platformInvoiceStamp,
  platformRenewalNote,
  suspendReasonError,
} from '../platformAdmin'

function entry(action: string, newValue: Record<string, unknown> = {}, oldValue: Record<string, unknown> = {}): AdminActivityEntry {
  return {
    id: '1', action, entity_type: '', entity_id: null, old_value: oldValue, new_value: newValue,
    created_at: '2026-12-04T05:00:00Z', actor_id: 'a', actor_name: 'Super', actor_email: 's@x.test',
    business_id: 'b', business_name: 'Toko Satu',
  }
}

describe('business standing', () => {
  it('shows suspension before billing state', () => {
    expect(businessStanding({ status: 'suspended', platform_status: 'active' }).label).toBe('Ditangguhkan')
    expect(businessStanding({ status: 'active', platform_status: 'past_due' })).toEqual({ tone: 'void', label: 'Menunggak' })
    expect(businessStanding({ status: 'active', platform_status: 'active' }).tone).toBe('paid')
    expect(businessStanding({ status: 'active', platform_status: 'not_subscribed' }).label).toBe('Belum berlangganan')
  })
})

describe('suspend reason', () => {
  it('needs 5 to 500 characters after trimming', () => {
    expect(suspendReasonError('  abc  ')).toMatch(/minimal 5/)
    expect(suspendReasonError('Tagihan belum dibayar')).toBeNull()
    expect(suspendReasonError('x'.repeat(501))).toMatch(/maksimal 500/)
    // Counted in characters, not UTF-16 units.
    expect(suspendReasonError('😀😀😀😀😀')).toBeNull()
  })
})

describe('stamps and labels', () => {
  it('marks overdue platform invoices', () => {
    expect(platformInvoiceStamp({ status: 'pending', overdue: true }).label).toBe('Terlambat')
    expect(platformInvoiceStamp({ status: 'pending', overdue: false }).label).toBe('Menunggu bayar')
    expect(platformInvoiceStamp({ status: 'paid', overdue: true }).label).toBe('Lunas')
  })

  it('names charge states', () => {
    expect(chargeStamp('review_required').label).toBe('Perlu ditinjau')
    expect(chargeStamp('succeeded').tone).toBe('paid')
    expect(chargeStamp('creating').label).toBe('Diproses')
  })

  it('formats chart months', () => {
    expect(monthLabel('2026-12')).toBe('Des 2026')
    expect(monthLabel('2027-01')).toBe('Jan 2027')
  })
})

describe('platform activity sentences', () => {
  it('describes every Super Admin action', () => {
    expect(platformActivityDescription(entry('suspend_business', { reason: 'Penipuan' }))).toBe('menangguhkan bisnis Toko Satu: Penipuan')
    expect(platformActivityDescription(entry('reactivate_business'))).toBe('mengaktifkan kembali bisnis Toko Satu')
    expect(platformActivityDescription(entry('mark_platform_invoice_paid', { amount: 300000, note: 'Transfer BCA' })))
      .toBe('menandai tagihan PayLanggan Rp 300.000 milik Toko Satu lunas (Transfer BCA)')
    expect(platformActivityDescription(entry('extend_platform_subscription', { months: 2 }))).toBe('memperpanjang langganan Toko Satu 2 bulan')
    expect(platformActivityDescription(entry('resolve_platform_charge', { status: 'failed' }))).toBe('menandai autopay Toko Satu gagal')
    expect(platformActivityDescription(entry('platform_duplicate_payment', { amount: 300000 })))
      .toBe('mencatat pembayaran checkout ganda Rp 300.000 dari Toko Satu untuk tagihan yang sudah lunas')
    expect(platformActivityDescription(entry('create_super_admin', { name: 'Rudi' }))).toBe('menambahkan super admin Rudi')
    expect(platformActivityDescription(entry('update_platform_invoice_settings'))).toBe('mengubah tampilan invoice PayLanggan')
    expect(platformActivityDescription(entry('update_platform_logo'))).toBe('mengunggah logo invoice PayLanggan')
    expect(platformActivityDescription(entry('update_platform_gateway', { environment: 'production', key_hint: 'a1b2' })))
      .toBe('mengganti kunci Xendit PayLanggan (mode production, berakhiran a1b2)')
    expect(platformActivityDescription(entry('update_platform_gateway'))).toBe('mengganti kunci Xendit PayLanggan (mode sandbox)')
    expect(platformActivityDescription(entry('remove_platform_gateway'))).toBe('menghapus kunci Xendit PayLanggan dari konsol')
    expect(platformActivityDescription(entry('deactivate_super_admin', {}, { name: 'Rudi' }))).toBe('menonaktifkan super admin Rudi')
    expect(platformActivityDescription(entry('unknown_thing'))).toBe('melakukan aksi unknown thing')
  })
})

describe('platformRenewalNote', () => {
  const fmt = (value: string) => `[${value}]`
  it('only promises a card debit when auto_debit is set', () => {
    expect(platformRenewalNote({ paid_through: '2027-01-03', auto_renew: true, auto_debit: true }, fmt))
      .toBe('Aktif sampai [2027-01-03], didebit otomatis dari kartu')
    expect(platformRenewalNote({ paid_through: '2027-01-03', auto_renew: true, auto_debit: false }, fmt))
      .toBe('Aktif sampai [2027-01-03], tagihan berikutnya dibayar manual')
    expect(platformRenewalNote({ paid_through: '2027-01-03', auto_renew: false, auto_debit: false }, fmt))
      .toBe('Aktif sampai [2027-01-03], tidak diperpanjang')
  })
  it('handles a plan that was never paid', () => {
    expect(platformRenewalNote({ paid_through: null, auto_renew: false, auto_debit: false }, fmt)).toBe('Belum pernah dibayar')
  })
})
