import type { InvoiceDetail, PlatformInvoiceDocument } from './api'
import { periodLabel } from './platformAdmin'
import type { InvoiceIssuer, InvoicePrintOptions } from './printInvoice'

// Platform invoices have no stored number; this short label is derived from
// the billing month and the start of the invoice ID so it stays stable and
// can be matched to the ID in the super admin console.
export function platformInvoiceNumber(invoice: { id: string; period_start: string }) {
  const month = /^(\d{4})-(\d{2})/.exec(invoice.period_start)
  const prefix = month ? `PL-${month[1]}${month[2]}` : 'PL'
  return `${prefix}-${invoice.id.replace(/-/g, '').slice(0, 8).toUpperCase()}`
}

/**
 * A platform invoice in the shape the business invoice print uses, so both
 * documents share one layout and PayLanggan's own invoice settings.
 */
export function platformInvoicePrint(doc: PlatformInvoiceDocument): { invoice: InvoiceDetail; issuer: InvoiceIssuer; options: InvoicePrintOptions } {
  const { invoice, seller } = doc
  const period = periodLabel(invoice.period_start, invoice.period_end)
  const description = `${invoice.plan_name} (${period})`
  return {
    invoice: {
      id: invoice.id,
      subscription_id: '',
      invoice_number: platformInvoiceNumber(invoice),
      amount: invoice.amount,
      status: invoice.status === 'void' ? 'cancelled' : invoice.status,
      due_date: invoice.due_date,
      paid_at: invoice.paid_at,
      created_at: invoice.created_at,
      customer_id: '',
      customer_name: invoice.business_name,
      customer_email: invoice.business_email || null,
      plan_name: invoice.plan_name,
      items: [{ id: invoice.id, invoice_id: invoice.id, item_type: 'plan', description, quantity: 1, unit_price: invoice.amount, subtotal: invoice.amount, meta: {}, created_at: invoice.created_at }],
    },
    issuer: { name: seller.name, meta: seller.meta },
    options: { billTo: { address: invoice.business_address, tax_id: invoice.business_tax_id }, platformIssued: true },
  }
}
