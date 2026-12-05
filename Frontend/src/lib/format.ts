export function formatCurrency(value: number): string {
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    maximumFractionDigits: 0,
  }).format(value)
}

export const billingCycleLabel: Record<string, string> = {
  monthly: 'Bulanan',
  yearly: 'Tahunan',
  weekly: 'Mingguan',
  daily: 'Harian',
}

export const subscriptionStatusLabel: Record<string, string> = {
  pending: 'Menunggu pembayaran',
  trial: 'Trial',
  active: 'Aktif',
  paused: 'Dijeda',
  cancelled: 'Dibatalkan',
}

/** A date, or a date and time, in Indonesian; "—" when empty. */
export function formatDate(value: string | null | undefined, withTime = false): string {
  if (!value) return '—'
  return new Date(value).toLocaleString('id-ID', withTime ? { dateStyle: 'medium', timeStyle: 'short' } : { dateStyle: 'medium' })
}
