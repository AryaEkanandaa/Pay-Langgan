import { describe, expect, it } from 'vitest'
import type { PlatformInvoiceDocument } from '../api'
import { platformInvoiceNumber, platformInvoicePrint } from '../platformInvoice'
import { invoicePrintHTML } from '../printInvoice'

const doc = (patch: Partial<PlatformInvoiceDocument['invoice']> = {}): PlatformInvoiceDocument => ({
  seller: { name: 'PT PayLanggan Indonesia', meta: { invoice: { tax_id: '99.888.777.6-555.000', footer_note: 'Terima kasih.' } } },
  invoice: {
    id: '5f3a7d58-59c2-49dd-b7dd-0a1b2c3d4e5f', amount: 300000, status: 'paid',
    period_start: '2026-12-07T00:00:00Z', period_end: '2027-01-07T00:00:00Z', due_date: '2026-12-07T00:00:00Z',
    paid_at: '2026-12-07T03:00:00Z', created_at: '2026-12-07T00:00:00Z', plan_name: 'PayLanggan Bulanan',
    business_name: 'Nusa Cloud', business_email: 'admin@nusa.test', business_address: 'Jl. Merdeka 1', business_tax_id: '01.234.567.8-901.000',
    ...patch,
  },
})

describe('platformInvoiceNumber', () => {
  it('uses the billing month and the start of the ID', () => {
    expect(platformInvoiceNumber({ id: '5f3a7d58-59c2-49dd-b7dd-0a1b2c3d4e5f', period_start: '2026-12-07T06:39:18Z' })).toBe('PL-202612-5F3A7D58')
  })

  it('still gives a label when the period is missing', () => {
    expect(platformInvoiceNumber({ id: '5f3a7d58-59c2-49dd-b7dd-0a1b2c3d4e5f', period_start: '' })).toBe('PL-5F3A7D58')
  })
})

describe('platformInvoicePrint', () => {
  it('prints with PayLanggan as the issuer and the business as the buyer', () => {
    const { invoice, issuer, options } = platformInvoicePrint(doc())
    expect(invoice.invoice_number).toBe('PL-202612-5F3A7D58')
    expect(invoice.items).toHaveLength(1)
    expect(invoice.items[0].description).toContain('PayLanggan Bulanan')
    const html = invoicePrintHTML(invoice, issuer, options)
    expect(html).toContain('PT PayLanggan Indonesia')
    expect(html).toContain('NPWP 99.888.777.6-555.000')
    expect(html).toContain('Nusa Cloud')
    expect(html).toContain('Jl. Merdeka 1')
    expect(html).toContain('NPWP 01.234.567.8-901.000')
    expect(html).not.toContain('melalui PayLanggan')
  })

  it('shows a void invoice as cancelled and leaves out a missing email', () => {
    const { invoice } = platformInvoicePrint(doc({ status: 'void', business_email: '' }))
    expect(invoice.status).toBe('cancelled')
    expect(invoice.customer_email).toBeNull()
  })
})
