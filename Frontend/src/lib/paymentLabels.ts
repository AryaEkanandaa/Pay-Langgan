const statusLabels: Record<string, string> = {
  success: 'Berhasil',
  completed: 'Selesai',
  failed: 'Gagal',
  pending: 'Menunggu',
  expired: 'Kedaluwarsa',
  created: 'Checkout dibuat',
  creating: 'Checkout dibuat',
  active: 'Menunggu pembayaran',
}

export function paymentStatusLabel(status: string) {
  return statusLabels[status] ?? status
}

export function providerLabel(provider: string) {
  if (provider === 'xendit') return 'Xendit'
  if (provider === 'midtrans') return 'Midtrans'
  if (provider === 'manual') return 'Manual'
  return provider
}

const failureReasons: Record<string, string> = {
  amount_outside_consent: 'Tidak didebit: jumlah invoice di luar batas persetujuan autopay',
  charge_outcome_uncertain: 'Hasil debit belum pasti',
  gateway_configuration_unavailable: 'Pengaturan payment gateway tidak tersedia',
  reconciliation_failed: 'Pengecekan status ke gateway gagal',
  session_creation_uncertain: 'Pembuatan checkout belum pasti',
  invoice_not_pending: 'Invoice sudah tidak menunggu pembayaran',
}

/** A readable reason for a failure code from payment history; unknown codes are shown as they are. */
export function failureReasonLabel(code: string) {
  return failureReasons[code] ?? code
}

/**
 * The note for a payment that autopay skipped because the invoice amount is
 * outside the customer's consent: no card was charged, the customer pays the
 * invoice themselves.
 */
export function failureNote(code: string | null): string | null {
  if (code !== 'amount_outside_consent') return null
  return 'Kartu pelanggan tidak didebit karena jumlah invoice di luar batas yang disetujui pelanggan untuk autopay. Pelanggan tidak menerima email "pembayaran gagal"; invoice tetap menunggu pembayaran dan bisa dibayar lewat link invoice. Perbarui persetujuan autopay bila jumlah ini memang benar.'
}

/** Status values accepted by the payment history filter. */
export const paymentStatusFilters = ['success', 'failed', 'pending', 'expired', 'active'] as const
