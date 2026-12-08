import { describe, expect, it } from 'vitest'
import type { BusinessDTO, InvoiceDetail } from '../api'
import { invoicePrintHTML } from '../printInvoice'

const invoice = (patch: Partial<InvoiceDetail> = {}): InvoiceDetail => ({
  id: 'inv-1', subscription_id: 'sub-1', invoice_number: 'INV-2026-0001', amount: 298000, status: 'paid',
  due_date: '2026-12-07T00:00:00Z', paid_at: '2026-12-05T03:00:00Z', created_at: '2026-12-01T03:00:00Z',
  customer_id: 'cus-1', customer_name: 'Budi', customer_email: 'budi@example.com', plan_name: 'Bisnis Bulanan',
  items: [
    { id: 'i1', invoice_id: 'inv-1', item_type: 'plan', description: 'Bisnis Bulanan', quantity: 1, unit_price: 249000, subtotal: 249000, meta: {}, created_at: '' },
    { id: 'i2', invoice_id: 'inv-1', item_type: 'addon', description: 'Notifikasi WhatsApp', quantity: 1, unit_price: 49000, subtotal: 49000, meta: {}, created_at: '' },
  ],
  ...patch,
})
const business = (invoiceMeta: Record<string, unknown> = {}): BusinessDTO => ({ id: 'biz-1', name: 'Nusa Cloud', status: 'active', meta: { invoice: invoiceMeta } })

describe('invoicePrintHTML', () => {
  it('lists every item with the total and status', () => {
    const html = invoicePrintHTML(invoice(), business())
    expect(html).toContain('INV-2026-0001')
    expect(html).toContain('Notifikasi WhatsApp')
    expect(html).toMatch(/Total Rp\s?298\.000/)
    expect(html).toContain('<span class="status">Lunas</span>')
    expect(html).toContain('Dibayar:')
  })

  it('falls back to one plan row when the invoice has no items', () => {
    const html = invoicePrintHTML(invoice({ items: [], status: 'pending', paid_at: null }), business())
    expect(html).toContain('<td>Bisnis Bulanan</td><td class="quantity">1</td>')
    expect(html).toContain('Menunggu Pembayaran')
    expect(html).not.toContain('Dibayar:')
  })

  it('escapes names, addresses and notes', () => {
    const html = invoicePrintHTML(
      invoice({ customer_name: '<img src=x onerror=alert(1)>' }),
      { ...business({ address: '"><script>alert(1)</script>', footer_note: "O'Neil & Co" }), name: '<b>Nusa</b>' },
    )
    expect(html).not.toContain('<script>alert(1)</script>')
    expect(html).not.toContain('<img src=x')
    expect(html).toContain('&lt;img src=x onerror=alert(1)&gt;')
    expect(html).toContain('O&#39;Neil &amp; Co')
    expect(html).toContain('&lt;b&gt;Nusa&lt;/b&gt;')
  })

  it('only uses a valid accent color', () => {
    expect(invoicePrintHTML(invoice(), business({ accent_color: '#12abEF' }))).toContain('color: #12abEF')
    const html = invoicePrintHTML(invoice(), business({ accent_color: 'red;} body{display:none' }))
    expect(html).not.toContain('display:none')
    expect(html).toContain('color: #3654ff')
  })

  it('only shows an https or inline image logo', () => {
    expect(invoicePrintHTML(invoice(), business({ logo_url: 'https://cdn.example.com/logo.png' }))).toContain('<img class="logo" src="https://cdn.example.com/logo.png"')
    expect(invoicePrintHTML(invoice(), business({ logo_url: 'data:image/png;base64,iVBORw0KGgo=' }))).toContain('<img class="logo"')
    for (const logo of ['javascript:alert(1)', 'http://example.com/logo.png', 'data:image/svg+xml;base64,PHN2Zz4=', 'https://x.com/a.png" onerror="alert(1)']) {
      expect(invoicePrintHTML(invoice(), business({ logo_url: logo }))).not.toContain('<img class="logo"')
    }
  })

  it('ignores invoice settings that are not an object', () => {
    const html = invoicePrintHTML(invoice(), { id: 'biz-1', name: 'Nusa Cloud', status: 'active', meta: { invoice: ['x'] } })
    expect(html).toContain('color: #3654ff')
  })

  it('defaults to the classic layout and rejects unknown layouts', () => {
    expect(invoicePrintHTML(invoice(), business())).toContain('<body class="layout-klasik">')
    expect(invoicePrintHTML(invoice(), business({ layout: 'modern' }))).toContain('<body class="layout-modern">')
    expect(invoicePrintHTML(invoice(), business({ layout: 'ringkas' }))).toContain('<body class="layout-ringkas">')
    expect(invoicePrintHTML(invoice(), business({ layout: '"><script>' }))).toContain('<body class="layout-klasik">')
  })

  it('shows the tax ID and signer, escaped', () => {
    const html = invoicePrintHTML(invoice(), business({ tax_id: '01.234.567.8-901.000', signer_name: '<b>Sari</b>', signer_title: 'Direktur & Pendiri' }))
    expect(html).toContain('NPWP 01.234.567.8-901.000')
    expect(html).toContain('&lt;b&gt;Sari&lt;/b&gt;')
    expect(html).toContain('Direktur &amp; Pendiri')
    expect(invoicePrintHTML(invoice(), business())).not.toContain('NPWP')
    expect(invoicePrintHTML(invoice(), business())).not.toContain('class="signature"')
  })

  it('shows payment instructions only while the invoice is unpaid', () => {
    const meta = { payment_instructions: 'Transfer ke BCA 123 <a/n Nusa>' }
    const unpaid = invoicePrintHTML(invoice({ status: 'pending', paid_at: null }), business(meta))
    expect(unpaid).toContain('Instruksi pembayaran')
    expect(unpaid).toContain('Transfer ke BCA 123 &lt;a/n Nusa&gt;')
    expect(invoicePrintHTML(invoice(), business(meta))).not.toContain('Instruksi pembayaran')
    expect(invoicePrintHTML(invoice({ status: 'cancelled' }), business(meta))).not.toContain('Instruksi pembayaran')
  })

  it('does not uppercase labels', () => {
    expect(invoicePrintHTML(invoice(), business())).not.toContain('uppercase')
  })

  it('names the business as the issuer unless PayLanggan bills', () => {
    expect(invoicePrintHTML(invoice(), business())).toContain('Invoice Nusa Cloud melalui PayLanggan.')
    expect(invoicePrintHTML(invoice(), business(), { platformIssued: true })).not.toContain('melalui PayLanggan')
  })

  it('escapes the billed address and NPWP', () => {
    const html = invoicePrintHTML(invoice(), business(), { billTo: { address: '<b>Jl. A</b>', tax_id: '01.2' } })
    expect(html).toContain('&lt;b&gt;Jl. A&lt;/b&gt;')
    expect(html).toContain('NPWP 01.2')
  })
})
