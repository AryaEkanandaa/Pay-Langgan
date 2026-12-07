import { describe, expect, it } from 'vitest'
import type { AuditLogEntry } from '../api'
import { activityActor, activityDescription, activityGroupOf, dayHeading, relativeTime } from '../activityLabels'

function entry(action: string, newValue: Record<string, unknown> = {}, oldValue: Record<string, unknown> = {}, actor: AuditLogEntry['actor'] = { id: 'u1', name: 'Ayu', role: 'sales', active: true }): AuditLogEntry {
  return { id: '1', action, entity_type: '', entity_id: null, old_value: oldValue, new_value: newValue, created_at: '2026-12-03T05:00:00Z', actor }
}

describe('activity sentences', () => {
  it('describes the example from the brief', () => {
    const item = entry('mark_invoice_paid', { number: 'INV-202612-0142', status: 'paid' })
    expect(`${activityActor(item)} ${activityDescription(item)}`).toBe('Ayu (Sales) menandai INV-202612-0142 lunas')
  })

  it('covers renames, roles, subscriptions and the system actor', () => {
    expect(activityDescription(entry('update_customer', { name: 'Budi Santoso' }, { name: 'Budi' }))).toBe('mengganti nama pelanggan Budi menjadi Budi Santoso')
    expect(activityDescription(entry('change_user_role', { name: 'Rina', role: 'finance' }, { name: 'Rina', role: 'sales' }))).toBe('mengubah peran Rina dari Sales menjadi Finance')
    expect(activityDescription(entry('pause_subscription', { customer: 'Alya', plan: 'Pro' }))).toBe('menjeda langganan Pro milik Alya')
    expect(activityDescription(entry('cancel_subscription'))).toBe('membatalkan sebuah langganan')
    expect(activityDescription(entry('cancel_subscription', { customer: 'Budi', plan: 'Pro', cancelled_invoices: ['INV-1'] }))).toBe('membatalkan langganan Pro milik Budi beserta 1 invoice yang belum dibayar')
    expect(activityDescription(entry('delete_add_on', {}, { name: 'Ekstra' }))).toBe('menghapus add-on Ekstra')
    expect(activityDescription(entry('update_payment_gateway', { provider: 'xendit', environment: 'sandbox' }))).toBe('menghubungkan payment gateway Xendit (Sandbox)')
    expect(activityActor(entry('create_customer', {}, {}, null))).toBe('Sistem')
    expect(activityGroupOf('delete_plan')).toBe('catalog')
    expect(activityDescription(entry('archive_customer', { name: 'Budi' }))).toBe('mengarsipkan pelanggan Budi')
    expect(activityDescription(entry('restore_customer', { name: 'Budi' }))).toBe('memulihkan pelanggan Budi dari arsip')
    const restored = entry('restore_customer', { name: 'Budi', source: 'checkout' }, {}, null)
    expect(`${activityActor(restored)} ${activityDescription(restored)}`).toBe('Sistem memulihkan pelanggan Budi dari arsip karena membeli lagi lewat checkout')
    expect(activityGroupOf('archive_customer')).toBe('customer')
  })

  it('describes email, autopay, renewal and logo actions', () => {
    const system = (action: string, next: Record<string, unknown> = {}, prev: Record<string, unknown> = {}) => {
      const item = entry(action, next, prev, null)
      return `${activityActor(item)} ${activityDescription(item)}`
    }
    expect(system('renew_subscription')).toBe('Sistem memperpanjang sebuah langganan')
    expect(system('customer_unsubscribed_reminders')).toBe('Sistem mencatat pelanggan berhenti menerima email pengingat')
    expect(system('customer_consented_autopay')).toBe('Sistem mencatat persetujuan pelanggan untuk pembayaran otomatis sebuah langganan')
    expect(activityDescription(entry('set_autopay', { enabled: true }))).toBe('mengaktifkan pembayaran otomatis untuk sebuah langganan')
    expect(activityDescription(entry('set_autopay', { enabled: false }))).toBe('menghentikan pembayaran otomatis untuk sebuah langganan')
    expect(activityDescription(entry('queue_invoice_email', { number: 'INV-1' }))).toBe('mengirim email invoice INV-1')
    expect(activityDescription(entry('retry_customer_email', { source: 'checkout' }))).toBe('mencoba lagi pengiriman email ke pelanggan')
    expect(activityDescription(entry('update_email_reminders', { enabled: false }, { enabled: true }))).toBe('menonaktifkan email pengingat pelanggan')
    expect(activityDescription(entry('remove_email_suppression', {}, { email: 'a@example.com' }))).toBe('mengizinkan lagi email ke a@example.com')
    expect(activityDescription(entry('update_business_logo'))).toBe('mengganti logo bisnis')
    expect(activityDescription(entry('remove_business_logo'))).toBe('menghapus logo bisnis')
    expect(activityGroupOf('retry_customer_email')).toBe('email')
    expect(activityGroupOf('update_business_logo')).toBe('branding')
    expect(activityGroupOf('set_autopay')).toBe('subscription')
    expect(activityGroupOf('autopay_outside_consent')).toBe('subscription')
    expect(system('autopay_outside_consent', { invoice_number: 'INV-7' })).toBe('Sistem tidak mendebit invoice INV-7 karena jumlahnya di luar batas persetujuan autopay')
  })

  it('describes pricing approval actions', () => {
    const request = { ...entry('request_pricing_change', { kind: 'update', label: 'Pro' }), entity_type: 'plan' }
    expect(activityDescription(request)).toBe('mengajukan perubahan harga plan Pro')
    expect(activityDescription({ ...entry('approve_pricing_change', { kind: 'create', label: 'HEMAT10' }), entity_type: 'coupon' })).toBe('menyetujui kupon baru HEMAT10')
    expect(activityDescription({ ...entry('reject_pricing_change', { kind: 'update', label: 'HEMAT10' }), entity_type: 'coupon' })).toBe('menolak perubahan diskon kupon HEMAT10')
    expect(activityDescription({ ...entry('approve_pricing_change', { kind: 'update', label: 'Seats' }), entity_type: 'add_on' })).toBe('menyetujui perubahan harga add-on Seats')
    expect(activityDescription({ ...entry('request_pricing_change', { kind: 'create', label: 'Basic' }), entity_type: 'plan' })).toBe('mengajukan plan baru Basic')
    expect(activityDescription({ ...entry('reject_pricing_change', { kind: 'create', label: 'Seats' }), entity_type: 'add_on' })).toBe('menolak add-on baru Seats')
    expect(activityGroupOf('reject_pricing_change')).toBe('pricing')
  })

  it('describes subscription cancellation requests', () => {
    expect(activityDescription(entry('request_subscription_cancel', { customer: 'Budi', plan: 'Pro' }))).toBe('mengajukan pembatalan langganan Pro milik Budi')
    expect(activityDescription(entry('approve_subscription_cancel', { label: 'Budi · Pro', kind: 'cancel' }))).toBe('menyetujui pembatalan langganan Budi · Pro')
    expect(activityDescription(entry('reject_subscription_cancel', { label: 'Budi · Pro', kind: 'cancel' }))).toBe('menolak pembatalan langganan Budi · Pro')
    expect(activityGroupOf('approve_subscription_cancel')).toBe('pricing')
  })

  it('formats relative times and day headings', () => {
    const now = new Date('2026-12-03T12:00:00')
    expect(relativeTime(new Date('2026-12-03T11:55:00').toISOString(), now)).toBe('5 menit yang lalu')
    expect(relativeTime(new Date('2026-12-03T11:59:50').toISOString(), now)).toBe('baru saja')
    expect(dayHeading(new Date('2026-12-03T08:00:00').toISOString(), now)).toBe('Hari ini')
    expect(dayHeading(new Date('2026-12-02T08:00:00').toISOString(), now)).toBe('Kemarin')
  })

  it('counts relative days by calendar day, matching the day heading', () => {
    const now = new Date('2026-12-07T09:00:00')
    const at = (local: string) => new Date(local).toISOString()
    // 34 hours ago, but two calendar days back.
    expect(relativeTime(at('2026-12-05T23:00:00'), now)).toBe('2 hari yang lalu')
    expect(dayHeading(at('2026-12-05T23:00:00'), now)).not.toBe('Kemarin')
    // 26 hours ago, one calendar day back.
    expect(relativeTime(at('2026-12-06T07:00:00'), now)).toBe('kemarin')
    // Recent hours stay in hours even across midnight.
    expect(relativeTime(at('2026-12-06T22:00:00'), now)).toBe('11 jam yang lalu')
  })
})
