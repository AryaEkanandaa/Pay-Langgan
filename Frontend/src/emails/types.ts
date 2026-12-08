export type EmailDate = Date | string

export interface BusinessBrand {
  name: string
  logoUrl?: string
  brandColor?: string
  address?: string
  supportEmail?: string
  supportUrl?: string
}

export interface Customer {
  name: string
  email: string
}

export interface InvoiceItem {
  name: string
  quantity: number
  unitPrice: number
  subtotal: number
}

export type InvoiceStatus = 'paid' | 'pending' | 'overdue' | 'failed' | 'cancelled' | 'refunded'

export interface Invoice {
  number: string
  status: InvoiceStatus
  issuedAt: EmailDate
  dueDate?: EmailDate
  paidAt?: EmailDate
  periodStart?: EmailDate
  periodEnd?: EmailDate
  paymentMethod?: string
  items: InvoiceItem[]
  subtotal: number
  discountTotal?: number
  tax?: number
  adminFee?: number
  total: number
  currency: 'IDR'
  url: string
}

export interface BaseEmailProps {
  brand: BusinessBrand
  customer: Customer
  invoice: Invoice
  subjectOverride?: string
  messageOverride?: string
  footerNote?: string
}

export interface PaymentSuccessProps extends BaseEmailProps {
  receiptUrl?: string
}

export interface InvoiceIssuedProps extends BaseEmailProps {
  paymentInstructions?: string
  publicActions?: {
    downloadPath: string
    checkoutPath?: string
  }
}

export interface PaymentFailedProps extends BaseEmailProps {
  failureReason: string
  retryAt?: EmailDate
  actionUrl: string
}

export interface TrialStartedProps {
  brand: BusinessBrand
  customer: Customer
  trial: {
    plan: string
    endsAt: EmailDate
    billingCycle: 'monthly' | 'yearly'
    amount: number
    items: Array<{ name: string; quantity: number; subtotal: number }>
    autoDebitEnabled: boolean
    paymentMethod?: string
  }
  subjectOverride?: string
  // Replaces the greeting; the automatic debit notice always stays.
  messageOverride?: string
  footerNote?: string
}

export interface TrialEndingProps {
  brand: BusinessBrand
  customer: Customer
  trial: {
    plan: string
    endsAt: EmailDate
  }
  subjectOverride?: string
  messageOverride?: string
  footerNote?: string
}

// Sign-in links (customer portal, password reset). The link is a one-time
// bearer token: it is shown as a button and as plain text, never logged.
export interface AccessLinkProps {
  brand: BusinessBrand
  recipient: string
  link: string
  expiresInMinutes: number
}

// PayLanggan's own notice to a business admin. Subject, heading and text are
// written by the API; actionUrl opens the dashboard.
export interface PlatformNoticeProps {
  brand: BusinessBrand
  recipient: string
  subject: string
  heading: string
  paragraphs: string[]
  items?: string[] | null
  actionLabel: string
  actionUrl: string
}

export interface EmailPropsByType {
  'payment-success': PaymentSuccessProps
  'invoice-issued': InvoiceIssuedProps
  'payment-failed': PaymentFailedProps
  'trial-started': TrialStartedProps
  'trial-ending': TrialEndingProps
  'portal-link': AccessLinkProps
  'password-reset': AccessLinkProps
  'platform-notice': PlatformNoticeProps
}

export type EmailType = keyof EmailPropsByType

export type EmailPayload = {
  [K in EmailType]: { type: K; props: EmailPropsByType[K] }
}[EmailType]
