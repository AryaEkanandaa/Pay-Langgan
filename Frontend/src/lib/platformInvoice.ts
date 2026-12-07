// Platform invoices have no stored number; this short label is derived from
// the billing month and the start of the invoice ID so it stays stable and
// can be matched to the ID in the super admin console.
export function platformInvoiceNumber(invoice: { id: string; period_start: string }) {
  const month = /^(\d{4})-(\d{2})/.exec(invoice.period_start)
  const prefix = month ? `PL-${month[1]}${month[2]}` : 'PL'
  return `${prefix}-${invoice.id.replace(/-/g, '').slice(0, 8).toUpperCase()}`
}
