import { describe, expect, it } from 'vitest'
import { invoiceStamp, paymentStamp, subscriptionStamp } from '../statusStamps'
import { subscriptionStatusLabel } from '../format'

describe('status stamps', () => {
  it('covers every subscription status', () => {
    expect(Object.keys(subscriptionStamp).sort()).toEqual(Object.keys(subscriptionStatusLabel).sort())
    expect(subscriptionStamp.active).toEqual({ tone: 'paid', label: 'Aktif' })
    expect(subscriptionStamp.cancelled.tone).toBe('void')
  })

  it('covers every invoice status', () => {
    expect(Object.keys(invoiceStamp).sort()).toEqual(['cancelled', 'failed', 'paid', 'pending'])
    expect(invoiceStamp.paid).toEqual({ tone: 'paid', label: 'Lunas' })
    expect(invoiceStamp.cancelled.tone).toBe('muted')
  })

  it('maps payment statuses, treating unknown ones as waiting', () => {
    expect(paymentStamp('success')).toEqual({ tone: 'paid', label: 'Lunas' })
    expect(paymentStamp('completed')).toEqual({ tone: 'paid', label: 'Lunas' })
    expect(paymentStamp('failed')).toEqual({ tone: 'void', label: 'Gagal' })
    expect(paymentStamp('expired')).toEqual({ tone: 'void', label: 'Kedaluwarsa' })
    expect(paymentStamp('pending')).toEqual({ tone: 'waiting', label: 'Menunggu bayar' })
    expect(paymentStamp('something_new')).toEqual({ tone: 'waiting', label: 'Menunggu bayar' })
  })
})
