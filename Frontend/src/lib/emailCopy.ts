// Custom subject and message per customer email kind, stored in
// businesses.meta.invoice.emails. The backend validates the same rules
// (Backend/internal/services/billing/email_copy.go); keep them in sync.

export type EmailCopyKind = 'invoice_issued' | 'invoice_due' | 'payment_succeeded' | 'payment_failed' | 'trial_started' | 'trial_ending'

export interface EmailCopy {
  subject: string
  message: string
}

export type EmailCopyMap = Partial<Record<EmailCopyKind, EmailCopy>>

export const maxEmailSubject = 150
export const maxEmailMessage = 1000

const invoicePlaceholders = ['business_name', 'customer_name', 'invoice_number', 'total', 'due_date']
const trialPlaceholders = ['business_name', 'customer_name', 'plan', 'trial_end']

export const emailPlaceholders: Record<EmailCopyKind, readonly string[]> = {
  invoice_issued: invoicePlaceholders,
  invoice_due: invoicePlaceholders,
  payment_succeeded: invoicePlaceholders,
  payment_failed: [...invoicePlaceholders, 'failure_reason'],
  trial_started: trialPlaceholders,
  trial_ending: trialPlaceholders,
}

export const placeholderLabels: Record<string, string> = {
  business_name: 'Nama bisnis',
  customer_name: 'Nama pelanggan',
  invoice_number: 'Nomor invoice',
  total: 'Total tagihan',
  due_date: 'Jatuh tempo',
  failure_reason: 'Alasan gagal',
  plan: 'Nama paket',
  trial_end: 'Akhir trial',
}

// Built-in text, shown as the field placeholder. An empty field keeps it.
export const emailCopyKinds: ReadonlyArray<{ kind: EmailCopyKind; label: string; note: string; defaults: EmailCopy }> = [
  {
    kind: 'invoice_issued', label: 'Invoice terbit', note: 'Dikirim saat invoice baru diterbitkan atau dikirim manual.',
    defaults: { subject: 'Invoice {{total}} - {{invoice_number}} - {{business_name}}', message: 'Invoice {{invoice_number}} sudah tersedia. Periksa rincian dan selesaikan pembayaran sebelum jatuh tempo.' },
  },
  {
    kind: 'invoice_due', label: 'Pengingat jatuh tempo', note: 'Dikirim dalam 24 jam sebelum invoice jatuh tempo bila pengingat email aktif. Bila terlambat, dikirim paling lambat 6 jam setelah jatuh tempo dengan teks bawaan "sudah jatuh tempo". Pelanggan bisa berhenti menerimanya.',
    defaults: { subject: 'Pengingat invoice {{invoice_number}} - {{business_name}}', message: 'Halo {{customer_name}}, invoice {{invoice_number}} sebesar {{total}} akan jatuh tempo pada {{due_date}}. Silakan lihat rincian dan lanjutkan pembayaran melalui tautan di bawah.' },
  },
  {
    kind: 'payment_succeeded', label: 'Pembayaran berhasil', note: 'Bukti pembayaran setelah invoice lunas.',
    defaults: { subject: 'Pembayaran berhasil {{total}} - {{invoice_number}} - {{business_name}}', message: 'Pembayaran untuk invoice {{invoice_number}} telah kami terima. Berikut rincian transaksi Anda.' },
  },
  {
    kind: 'payment_failed', label: 'Pembayaran gagal', note: 'Dikirim saat pembayaran kartu otomatis gagal.',
    defaults: { subject: 'Pembayaran gagal {{total}} - {{invoice_number}} - {{business_name}}', message: 'Pembayaran invoice {{invoice_number}} belum berhasil. Periksa penyebabnya dan perbarui metode pembayaran agar langganan dapat berlanjut.' },
  },
  {
    kind: 'trial_started', label: 'Trial dimulai', note: 'Pesan menggantikan sapaan pembuka. Keterangan penagihan setelah trial selalu tampil.',
    defaults: { subject: 'Trial dimulai - {{business_name}}', message: 'Halo {{customer_name}},' },
  },
  {
    kind: 'trial_ending', label: 'Trial segera berakhir', note: 'Pengingat sebelum masa trial berakhir. Pelanggan bisa berhenti menerimanya.',
    defaults: { subject: 'Trial segera berakhir - {{business_name}}', message: 'Masa trial paket {{plan}} berakhir pada {{trial_end}}. Hubungi {{business_name}} bila ingin mengubah atau membatalkan langganan sebelum tanggal tersebut.' },
  },
]

export const emailCopyKindValues = emailCopyKinds.map((entry) => entry.kind)

function isKind(value: string): value is EmailCopyKind {
  return (emailCopyKindValues as string[]).includes(value)
}

function text(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

// readEmailCopy reads meta.invoice. The older email_subject/email_message
// fields count as invoice_issued when that kind has no text of its own.
export function readEmailCopy(settings: Record<string, unknown> | null | undefined): EmailCopyMap {
  const result: EmailCopyMap = {}
  const emails = settings?.emails
  if (emails && typeof emails === 'object' && !Array.isArray(emails)) {
    for (const [kind, value] of Object.entries(emails as Record<string, unknown>)) {
      if (!isKind(kind) || !value || typeof value !== 'object') continue
      const entry = value as Record<string, unknown>
      result[kind] = { subject: text(entry.subject), message: text(entry.message) }
    }
  }
  const issued = result.invoice_issued ?? { subject: '', message: '' }
  result.invoice_issued = {
    subject: issued.subject || text(settings?.email_subject),
    message: issued.message || text(settings?.email_message),
  }
  return compactEmailCopy(result)
}

// compactEmailCopy drops kinds without any custom text.
export function compactEmailCopy(map: EmailCopyMap): EmailCopyMap {
  const result: EmailCopyMap = {}
  for (const kind of emailCopyKindValues) {
    const entry = map[kind]
    if (entry && (entry.subject.trim() || entry.message.trim())) result[kind] = { subject: entry.subject, message: entry.message }
  }
  return result
}

const placeholderPattern = /\{\{([^{}]*)\}\}/g

export function unknownPlaceholders(kind: EmailCopyKind, value: string): string[] {
  const allowed = emailPlaceholders[kind]
  const unknown = new Set<string>()
  for (const match of value.matchAll(placeholderPattern)) {
    if (!allowed.includes(match[1])) unknown.add(match[1])
  }
  return [...unknown]
}

// validateEmailCopy returns an error message, or null when the text is valid.
export function validateEmailCopy(kind: EmailCopyKind, copy: EmailCopy): string | null {
  if ([...copy.subject].length > maxEmailSubject) return `Subjek maksimal ${maxEmailSubject} karakter.`
  if (/[\r\n]/.test(copy.subject)) return 'Subjek harus satu baris.'
  if ([...copy.message].length > maxEmailMessage) return `Pesan maksimal ${maxEmailMessage} karakter.`
  const unknown = unknownPlaceholders(kind, copy.subject + '\n' + copy.message)
  if (unknown.length > 0) return `Placeholder {{${unknown[0]}}} tidak tersedia untuk jenis email ini.`
  return null
}

export function fillPlaceholders(value: string, values: Record<string, string>): string {
  return value.replace(placeholderPattern, (match, name: string) => (name in values ? values[name] : match))
}
