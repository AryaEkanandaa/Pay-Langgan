import type { StampTone } from '../components/ui/StatusStamp'

export const subscriptionStamp: Record<string, { tone: StampTone; label: string }> = {
  active: { tone: 'paid', label: 'Aktif' },
  trial: { tone: 'info', label: 'Masa trial' },
  pending: { tone: 'waiting', label: 'Menunggu bayar' },
  paused: { tone: 'waiting', label: 'Dijeda' },
  cancelled: { tone: 'void', label: 'Dibatalkan' },
}

export function paymentStamp(status: string): { tone: StampTone; label: string } {
  if (status === 'success' || status === 'completed') return { tone: 'paid', label: 'Lunas' }
  if (status === 'failed') return { tone: 'void', label: 'Gagal' }
  if (status === 'expired') return { tone: 'void', label: 'Kedaluwarsa' }
  return { tone: 'waiting', label: 'Menunggu bayar' }
}
export const invoiceStamp: Record<string, { tone: StampTone; label: string }> = {
  pending: { tone: 'waiting', label: 'Menunggu bayar' },
  paid: { tone: 'paid', label: 'Lunas' },
  failed: { tone: 'void', label: 'Gagal' },
  cancelled: { tone: 'muted', label: 'Dibatalkan' },
}
