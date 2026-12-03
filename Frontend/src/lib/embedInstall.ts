import type { EmbedSite } from './api'
import type { StampTone } from '../components/ui/StatusStamp'
import { relativeTime } from './activityLabels'

export interface InstallSummary {
  tone: StampTone
  label: string
  detail: string
}

/** Status line for the script install check of one site. */
export function installSummary(site: Pick<EmbedSite, 'origin' | 'install_status' | 'last_seen_at' | 'checkout_buttons'>, now = new Date()): InstallSummary {
  if (site.install_status === 'installed' && site.last_seen_at) {
    const buttons = site.checkout_buttons ?? 0
    const count = buttons > 0 ? `${buttons} tombol checkout` : 'belum ada tombol checkout'
    return { tone: 'paid', label: 'Terpasang', detail: `Terakhir terlihat ${relativeTime(site.last_seen_at, now)}, ${count}.` }
  }
  if (!site.origin) {
    return { tone: 'waiting', label: 'Belum terdeteksi', detail: 'Isi domain website Anda agar pemasangan skrip bisa diperiksa.' }
  }
  return { tone: 'waiting', label: 'Belum terdeteksi', detail: 'Tempel skrip header di <head> halaman, lalu buka halaman website Anda sekali.' }
}

/** Accepts "tokoanda.com" or a full origin; returns the origin to send, or null when invalid. */
export function normalizeWebsite(value: string): string | null {
  const trimmed = value.trim()
  if (!trimmed) return ''
  try {
    const url = new URL(/^[a-z][a-z0-9+.-]*:\/\//i.test(trimmed) ? trimmed : `https://${trimmed}`)
    if (url.pathname !== '/' || url.search || url.hash || url.username || url.password) return null
    const local = url.hostname === 'localhost' || url.hostname === '127.0.0.1'
    if (url.protocol !== 'https:' && !(url.protocol === 'http:' && local)) return null
    return url.origin
  } catch {
    return null
  }
}
