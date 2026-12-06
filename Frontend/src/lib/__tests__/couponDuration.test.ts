import { describe, expect, it } from 'vitest'
import { couponDurationError, couponDurationLabel, discountDurationText, remainingDiscountText } from '../couponDuration'

describe('coupon duration', () => {
  it('labels each duration', () => {
    expect(couponDurationLabel('once')).toBe('Sekali')
    expect(couponDurationLabel('repeating', 3)).toBe('3 tagihan')
    expect(couponDurationLabel('forever')).toBe('Selamanya')
    expect(couponDurationLabel(undefined)).toBe('')
  })

  it('explains the discount in a preview', () => {
    expect(discountDurationText('once')).toBe('Diskon hanya untuk tagihan pertama.')
    expect(discountDurationText('repeating', 1)).toBe('Diskon hanya untuk tagihan pertama.')
    expect(discountDurationText('repeating', 6)).toBe('Diskon untuk 6 tagihan pertama.')
    expect(discountDurationText('forever')).toBe('Diskon untuk setiap tagihan.')
    expect(discountDurationText('')).toBe('')
  })

  it('shows what is left on a subscription', () => {
    expect(remainingDiscountText('forever', null)).toBe('Diskon untuk setiap tagihan')
    expect(remainingDiscountText('repeating', 2)).toBe('Sisa 2 tagihan berdiskon')
    expect(remainingDiscountText('once', 0)).toBe('Jatah diskon sudah habis; tagihan berikutnya harga normal')
  })

  it('checks the number of discounted invoices', () => {
    expect(couponDurationError('once', '')).toBeNull()
    expect(couponDurationError('repeating', '3')).toBeNull()
    expect(couponDurationError('repeating', '')).not.toBeNull()
    expect(couponDurationError('repeating', '0')).not.toBeNull()
    expect(couponDurationError('repeating', '1.5')).not.toBeNull()
    expect(couponDurationError('repeating', '121')).not.toBeNull()
  })
})
