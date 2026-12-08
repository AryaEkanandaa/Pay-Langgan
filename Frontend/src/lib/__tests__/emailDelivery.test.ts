import { describe, expect, it } from 'vitest'
import { canLiftSuppression, deliveryErrorLabel, deliveryStatusText } from '../emailDelivery'

describe('email delivery status', () => {
  it('labels every status, including emails cancelled for a settled invoice', () => {
    expect(deliveryStatusText({ status: 'sent' })).toBe('Terkirim')
    expect(deliveryStatusText({ status: 'failed', last_error: 'smtp_rejected' })).toBe('Pengiriman gagal')
    expect(deliveryStatusText({ status: 'cancelled', last_error: 'invoice_not_pending' }))
      .toBe('Tidak dikirim: Invoice sudah lunas atau dibatalkan, jadi email tidak perlu dikirim.')
    expect(deliveryStatusText({ status: 'cancelled', last_error: null })).toBe('Tidak dikirim')
    expect(deliveryStatusText({ status: 'cancelled', last_error: 'manual_test_cleanup' })).toBe('Tidak dikirim')
  })
})

describe('email delivery errors', () => {
  it('explains known codes and falls back for unknown ones', () => {
    expect(deliveryErrorLabel('recipient_suppressed')).toContain('diblokir')
    expect(deliveryErrorLabel('customer_unsubscribed')).toContain('berhenti menerima')
    expect(deliveryErrorLabel('something_new')).toContain('Pengiriman belum berhasil')
    expect(deliveryErrorLabel(undefined)).toBeNull()
  })

  it('offers lifting only for suppressed recipients', () => {
    expect(canLiftSuppression('recipient_suppressed')).toBe(true)
    expect(canLiftSuppression('delivery_failed')).toBe(false)
  })
})
