import type { InvoiceDetail, JSONMap } from './api'
import { compactEmailCopy, readEmailCopy, type EmailCopyMap } from './emailCopy'

export type InvoiceLayout = 'klasik' | 'modern' | 'ringkas'

export interface InvoiceAppearance {
  logo_url: string
  accent_color: string
  address: string
  footer_note: string
  layout: InvoiceLayout
  tax_id: string
  payment_instructions: string
  signer_name: string
  signer_title: string
  emails: EmailCopyMap
  reply_to: string
  auto_send: boolean
}

export const invoiceLayouts: ReadonlyArray<{ id: InvoiceLayout; label: string; note: string }> = [
  { id: 'klasik', label: 'Klasik', note: 'Garis aksen di bawah kop' },
  { id: 'modern', label: 'Modern', note: 'Kop berwarna penuh' },
  { id: 'ringkas', label: 'Ringkas', note: 'Padat, hemat kertas' },
]

export const accentPresets = ['#3654ff', '#0f766e', '#16a34a', '#d97706', '#dc2626', '#1f2937'] as const

export const invoiceFieldLimits = {
  tax_id: 30,
  payment_instructions: 500,
  signer_name: 80,
  signer_title: 80,
} as const

export const defaultAppearance: InvoiceAppearance = {
  emails: {},
  reply_to: '',
  auto_send: false,
  logo_url: '',
  accent_color: '#3654ff',
  address: '',
  footer_note: 'Terima kasih telah menggunakan layanan kami.',
  layout: 'klasik',
  tax_id: '',
  payment_instructions: '',
  signer_name: '',
  signer_title: '',
}

export function isInvoiceLayout(value: unknown): value is InvoiceLayout {
  return value === 'klasik' || value === 'modern' || value === 'ringkas'
}

/** Reads the saved invoice settings; anything missing or malformed uses the default. */
export function readAppearance(meta?: JSONMap | null): InvoiceAppearance {
  const raw = meta?.invoice
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return defaultAppearance

  const saved = raw as Record<string, unknown>
  const text = (key: keyof InvoiceAppearance) => typeof saved[key] === 'string' ? saved[key] as string : defaultAppearance[key] as string
  return {
    emails: readEmailCopy(saved),
    reply_to: text('reply_to'),
    auto_send: saved.auto_send === true,
    logo_url: text('logo_url'),
    accent_color: text('accent_color'),
    address: text('address'),
    footer_note: text('footer_note'),
    layout: isInvoiceLayout(saved.layout) ? saved.layout : defaultAppearance.layout,
    tax_id: text('tax_id'),
    payment_instructions: text('payment_instructions'),
    signer_name: text('signer_name'),
    signer_title: text('signer_title'),
  }
}

// The stored settings: empty email kinds are left out, so they use the
// built-in text. Older email_subject/email_message are replaced by emails.
export function storedAppearance(appearance: InvoiceAppearance): JSONMap {
  return { ...appearance, emails: compactEmailCopy(appearance.emails) } as unknown as JSONMap
}

/** Example invoice for the live preview; never sent anywhere. */
export function sampleInvoice(now = new Date()): InvoiceDetail {
  const day = 24 * 60 * 60 * 1000
  const created = new Date(now.getTime()).toISOString()
  const due = new Date(now.getTime() + 7 * day).toISOString()
  return {
    id: 'contoh', subscription_id: 'contoh', invoice_number: 'INV-CONTOH-0001', amount: 298000, status: 'pending',
    due_date: due, paid_at: null, created_at: created,
    customer_id: 'contoh', customer_name: 'PT Contoh Pelanggan', customer_email: 'tagihan@contoh.co.id', plan_name: 'Paket Bisnis Bulanan',
    items: [
      { id: 'c1', invoice_id: 'contoh', item_type: 'plan', description: 'Paket Bisnis Bulanan', quantity: 1, unit_price: 249000, subtotal: 249000, meta: {}, created_at: created },
      { id: 'c2', invoice_id: 'contoh', item_type: 'addon', description: 'Notifikasi WhatsApp', quantity: 1, unit_price: 49000, subtotal: 49000, meta: {}, created_at: created },
    ],
  }
}
