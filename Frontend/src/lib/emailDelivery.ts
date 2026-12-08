// Explains the last_error code of a customer email delivery
// (Backend/internal/services/delivery and the email workers).

const deliveryErrors: Record<string, string> = {
  renderer_unavailable: 'Layanan template email sedang tidak aktif. Email dicoba lagi otomatis.',
  render_failed: 'Email tidak dapat disusun dari pengaturan saat ini. Periksa tampilan invoice.',
  recipient_suppressed: 'Alamat ini diblokir karena email sebelumnya ditolak server penerima atau dilaporkan sebagai spam.',
  invalid_recipient: 'Alamat email pelanggan tidak valid.',
  smtp_auth: 'Server email PayLanggan menolak login pengirim.',
  smtp_config: 'Konfigurasi server email PayLanggan belum lengkap.',
  smtp_rejected: 'Server email penerima menolak pesan ini.',
  smtp_unavailable: 'Server email sedang tidak dapat dihubungi. Email dicoba lagi otomatis.',
  smtp_tls_unavailable: 'Koneksi aman ke server email tidak tersedia.',
  delivery_failed: 'Pengiriman belum berhasil setelah beberapa percobaan.',
  attempts_exhausted: 'Pengiriman belum berhasil setelah beberapa percobaan.',
  link_expired: 'Tautan di email sudah kedaluwarsa sebelum terkirim.',
  token_invalid: 'Tautan di email tidak lagi berlaku.',
  invoice_not_pending: 'Invoice sudah lunas atau dibatalkan, jadi email tidak perlu dikirim.',
  invoice_not_paid: 'Bukti pembayaran hanya dikirim untuk invoice yang sudah lunas.',
  reminder_not_applicable: 'Pengingat tidak diperlukan lagi.',
  link_not_applicable: 'Tautan tidak diperlukan lagi.',
  customer_unsubscribed: 'Pelanggan memilih berhenti menerima pengingat.',
}

export function deliveryErrorLabel(code?: string | null): string | null {
  if (!code) return null
  return deliveryErrors[code] ?? 'Pengiriman belum berhasil. Periksa alamat email dan konfigurasi pengirim.'
}

const deliveryStatuses: Record<string, string> = {
  queued: 'Dalam antrean',
  sending: 'Sedang diproses',
  sent: 'Terkirim',
  previewed: 'Preview dibuat (belum dikirim)',
  failed: 'Pengiriman gagal',
  cancelled: 'Tidak dikirim',
}

// The status line of an invoice email. A cancelled email says why when the
// reason is known (usually the invoice was paid or cancelled before the worker
// sent it); an unknown reason is left out, since the generic "not delivered"
// text would contradict a cancellation.
export function deliveryStatusText(delivery: { status: string; last_error?: string | null }): string {
  const label = deliveryStatuses[delivery.status] ?? delivery.status
  if (delivery.status !== 'cancelled') return label
  const reason = delivery.last_error ? deliveryErrors[delivery.last_error] : undefined
  return reason ? `${label}: ${reason}` : label
}

// Only blocks from bounces (not spam complaints) can be lifted by a business.
export function canLiftSuppression(code?: string | null): boolean {
  return code === 'recipient_suppressed'
}
