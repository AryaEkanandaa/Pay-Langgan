import { describe, expect, it } from 'vitest'
import { discountError, priceError } from '../money'

describe('priceError', () => {
  it('accepts whole rupiah within the invoice limit', () => {
    expect(priceError('150000')).toBeNull()
    expect(priceError(' 1 ')).toBeNull()
    expect(priceError('9999999999')).toBeNull()
  })

  it('rejects blanks, cents, zero and amounts past the limit', () => {
    expect(priceError('')).toBe('Isi harga.')
    expect(priceError('1000.50')).toMatch(/rupiah bulat/)
    expect(priceError('150.000')).toMatch(/rupiah bulat/)
    expect(priceError('-5')).toMatch(/rupiah bulat/)
    expect(priceError('0')).toMatch(/lebih dari 0/)
    expect(priceError('10000000000')).toMatch(/paling besar/)
  })

  it('keeps a saved price that predates the rules', () => {
    expect(priceError('1000.5', 1000.5)).toBeNull()
    expect(priceError('1000.75', 1000.5)).toMatch(/rupiah bulat/)
  })
})

describe('discountError', () => {
  it('checks percentages', () => {
    expect(discountError('percentage', '10')).toBeNull()
    expect(discountError('percentage', '12.5')).toBeNull()
    expect(discountError('percentage', '100')).toBeNull()
    expect(discountError('percentage', '100.01')).toMatch(/sampai 100/)
    expect(discountError('percentage', '0')).toMatch(/lebih dari 0/)
    expect(discountError('percentage', '12.345')).toMatch(/dua angka desimal/)
  })

  it('checks fixed discounts', () => {
    expect(discountError('fixed', '25000')).toBeNull()
    expect(discountError('fixed', '2500.5')).toMatch(/rupiah bulat/)
    expect(discountError('fixed', '10000000000')).toMatch(/paling besar/)
    expect(discountError('fixed', '')).toBe('Isi nilai diskon.')
  })

  it('keeps a saved discount, but not when its type changes', () => {
    expect(discountError('fixed', '2500.5', { type: 'fixed', value: 2500.5 })).toBeNull()
    expect(discountError('percentage', '2500.5', { type: 'fixed', value: 2500.5 })).not.toBeNull()
  })
})
