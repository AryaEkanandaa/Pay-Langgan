import { describe, expect, it } from 'vitest'
import { canLiftSuppression, deliveryErrorLabel } from '../emailDelivery'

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
