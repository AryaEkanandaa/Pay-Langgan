/** How many invoices of a subscription carry a coupon's discount. */
export type CouponDuration = 'once' | 'repeating' | 'forever'

/** The most invoices a repeating coupon can discount (same as the backend). */
export const maxCouponCycles = 120

export const couponDurationOptions: Array<{ value: CouponDuration; label: string }> = [
  { value: 'once', label: 'Sekali (tagihan pertama saja)' },
  { value: 'repeating', label: 'Beberapa tagihan' },
  { value: 'forever', label: 'Selamanya' },
]

/** Short label for the coupon list and approvals: "Sekali", "3 tagihan", "Selamanya". */
export function couponDurationLabel(duration: string | null | undefined, cycles?: number | null): string {
  switch (duration) {
    case 'once':
      return 'Sekali'
    case 'repeating':
      return cycles ? `${cycles} tagihan` : 'Beberapa tagihan'
    case 'forever':
      return 'Selamanya'
    default:
      return ''
  }
}

/** The sentence shown under a discount in a price preview. */
export function discountDurationText(duration: string | null | undefined, cycles?: number | null): string {
  switch (duration) {
    case 'once':
      return 'Diskon hanya untuk tagihan pertama.'
    case 'repeating':
      return cycles === 1 ? 'Diskon hanya untuk tagihan pertama.' : `Diskon untuk ${cycles} tagihan pertama.`
    case 'forever':
      return 'Diskon untuk setiap tagihan.'
    default:
      return ''
  }
}

/** What is left of a discount on one subscription. remaining is null for forever. */
export function remainingDiscountText(duration: string | null | undefined, remaining: number | null | undefined): string {
  if (duration === 'forever' || remaining === null || remaining === undefined) return 'Diskon untuk setiap tagihan'
  if (remaining <= 0) return 'Jatah diskon sudah habis; tagihan berikutnya harga normal'
  return `Sisa ${remaining} tagihan berdiskon`
}

/**
 * Checks the duration fields of the coupon form; returns the message to show,
 * or null when they are fine.
 */
export function couponDurationError(duration: CouponDuration, cycles: string): string | null {
  if (duration !== 'repeating') return null
  const value = Number(cycles)
  if (cycles.trim() === '' || !Number.isInteger(value) || value < 1 || value > maxCouponCycles) {
    return `Jumlah tagihan berdiskon harus angka bulat 1 sampai ${maxCouponCycles}.`
  }
  return null
}
