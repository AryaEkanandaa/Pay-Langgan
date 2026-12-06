import type { EmailDate } from '../types'

export function formatRupiah(amount: number): string {
  if (!Number.isFinite(amount)) return 'Rp 0'
  const absolute = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 }).format(Math.abs(amount))
  return `${amount < 0 ? '-' : ''}Rp ${absolute}`
}

export function formatDate(value?: EmailDate): string | undefined {
  if (!value) return undefined
  const date = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(date.getTime())) return undefined
  return new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'Asia/Makassar' }).format(date)
}

export function safeHttpsUrl(value?: string): string | undefined {
  if (!value) return undefined
  try {
    const url = new URL(value)
    if (url.protocol !== 'https:' || url.username || url.password) return undefined
    return url.toString()
  } catch { return undefined }
}

let localAssets = false

// allowLocalAssets lets logos served by a local development API
// (http://localhost or 127.0.0.1) appear in previews. Only the render server
// turns it on, when EMAIL_ALLOW_LOCAL_ASSETS=1.
export function allowLocalAssets(enabled: boolean): void {
  localAssets = enabled
}

function localAssetUrl(value?: string): string | undefined {
  if (!localAssets || !value) return undefined
  try {
    const url = new URL(value)
    const local = url.hostname === 'localhost' || url.hostname === '127.0.0.1'
    if (!local || !['http:', 'https:'].includes(url.protocol) || url.username || url.password) return undefined
    return url.toString()
  } catch { return undefined }
}

export function safeLogoUrl(value?: string): string | undefined {
  const url = safeHttpsUrl(value) ?? localAssetUrl(value)
  if (!url) return undefined
  return /\.(png|jpe?g)$/i.test(new URL(url).pathname) ? url : undefined
}

export function safeBrandColor(value?: string): string {
  return value && /^#[0-9a-fA-F]{6}$/.test(value) ? value : '#3B4EFF'
}
