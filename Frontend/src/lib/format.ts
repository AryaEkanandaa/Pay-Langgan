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

/** The short Indonesian name of a time zone: "WITA" for Asia/Makassar, "WIB", "WIT", or the zone itself. */
export function timeZoneLabel(timeZone: string): string {
  try {
    return new Intl.DateTimeFormat('id-ID', { timeZone, timeZoneName: 'short' }).formatToParts(new Date()).find((part) => part.type === 'timeZoneName')?.value ?? timeZone
  } catch {
    return timeZone
  }
}

/** A long date and time in timeZone with the zone's name, e.g. "8 Desember 2026 pukul 08.26 WITA". */
export function formatDateTimeIn(timeZone: string, date = new Date()): string {
  return `${date.toLocaleString('id-ID', { dateStyle: 'long', timeStyle: 'short', timeZone })} ${timeZoneLabel(timeZone)}`
}
