import { describe, expect, it } from 'vitest'
import { defaultAppearance, readAppearance, sampleInvoice, storedAppearance } from '../invoiceAppearance'

describe('readAppearance', () => {
  it('uses defaults when nothing is saved', () => {
    expect(readAppearance(null)).toEqual(defaultAppearance)
    expect(readAppearance({ invoice: ['x'] })).toEqual(defaultAppearance)
  })

  it('keeps older settings and fills the new fields with defaults', () => {
    const result = readAppearance({ invoice: { accent_color: '#123456', address: 'Jl. Merdeka 1', footer_note: 'Terima kasih' } })
    expect(result.accent_color).toBe('#123456')
    expect(result.address).toBe('Jl. Merdeka 1')
    expect(result.layout).toBe('klasik')
    expect(result.tax_id).toBe('')
    expect(result.payment_instructions).toBe('')
    expect(result.signer_name).toBe('')
  })

  it('reads the new fields and rejects an unknown layout or wrong types', () => {
    const result = readAppearance({ invoice: { layout: 'modern', tax_id: '01.234', payment_instructions: 'BCA', signer_name: 'Sari', signer_title: 'Direktur' } })
    expect(result).toMatchObject({ layout: 'modern', tax_id: '01.234', payment_instructions: 'BCA', signer_name: 'Sari', signer_title: 'Direktur' })
    expect(readAppearance({ invoice: { layout: 'mewah', tax_id: 42 } })).toMatchObject({ layout: 'klasik', tax_id: '' })
  })

  it('round-trips through the stored form', () => {
    const appearance = { ...defaultAppearance, layout: 'ringkas' as const, tax_id: '99', signer_name: 'Budi' }
    expect(readAppearance({ invoice: storedAppearance(appearance) })).toEqual(appearance)
  })
})

describe('sampleInvoice', () => {
  it('is an unpaid example whose items add up to the total', () => {
    const invoice = sampleInvoice(new Date('2026-12-08T00:00:00Z'))
    expect(invoice.status).toBe('pending')
    expect(invoice.items.reduce((sum, item) => sum + item.subtotal, 0)).toBe(invoice.amount)
    expect(new Date(invoice.due_date ?? '').getTime()).toBeGreaterThan(new Date(invoice.created_at).getTime())
  })
})
