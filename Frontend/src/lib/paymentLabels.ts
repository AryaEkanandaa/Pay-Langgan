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

/** Status values accepted by the payment history filter. */
export const paymentStatusFilters = ['success', 'failed', 'pending', 'expired', 'active'] as const
