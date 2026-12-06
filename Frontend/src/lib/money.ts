/**
 * Money rules shared with the backend (utils.WholeRupiah, utils.ValidDiscount):
 * prices and fixed discounts are whole rupiah up to Rp9.999.999.999 (what an
 * invoice can hold); a percentage discount is above 0, at most 100, with at
 * most two decimals. A value kept as it was is accepted, so items saved before
 * these rules can still be edited.
 */
export const MAX_RUPIAH = 9_999_999_999

const wholeRupiah = /^\d+$/

/** The problem with a price typed in a form, or null. `current` is the saved price. */
export function priceError(value: string, current?: number): string | null {
  const text = value.trim()
  if (!text) return 'Isi harga.'
  if (current !== undefined && Number(text) === current) return null
  if (!wholeRupiah.test(text)) return 'Harga harus rupiah bulat, tanpa titik atau sen.'
  const amount = Number(text)
  if (amount < 1) return 'Harga harus lebih dari 0.'
  if (amount > MAX_RUPIAH) return 'Harga paling besar Rp9.999.999.999.'
  return null
}

/** The problem with a coupon discount typed in a form, or null. `current` is the saved discount. */
export function discountError(type: string, value: string, current?: { type: string; value: number }): string | null {
  const text = value.trim()
  if (!text) return 'Isi nilai diskon.'
  if (current && current.type === type && Number(text) === current.value) return null
  if (type === 'percentage') {
    if (!/^\d+(\.\d{1,2})?$/.test(text)) return 'Diskon persen paling banyak dua angka desimal, pakai titik (contoh 12.5).'
    const percent = Number(text)
    if (percent <= 0 || percent > 100) return 'Diskon persen harus lebih dari 0 sampai 100.'
    return null
  }
  if (!wholeRupiah.test(text)) return 'Diskon nominal harus rupiah bulat, tanpa titik atau sen.'
  const amount = Number(text)
  if (amount < 1) return 'Diskon nominal harus lebih dari 0.'
  if (amount > MAX_RUPIAH) return 'Diskon nominal paling besar Rp9.999.999.999.'
  return null
}
