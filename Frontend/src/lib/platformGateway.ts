import type { PlatformGatewaySummary } from './api'

/** Where PayLanggan's Xendit key comes from, for the console. */
export function gatewaySourceLabel(summary: Pick<PlatformGatewaySummary, 'source'>) {
  if (summary.source === 'database') return 'Disimpan di konsol'
  if (summary.source === 'env') return 'Dari .env server'
  return 'Belum diatur'
}

/** A 6-digit authenticator code. */
export function validTOTPCode(code: string) {
  return /^\d{6}$/.test(code.trim())
}

/**
 * Xendit secret keys say their mode: xnd_development_ (sandbox) or
 * xnd_production_. Returns a hint when the key does not match the mode.
 */
export function xenditKeyModeHint(environment: 'sandbox' | 'production', secret: string) {
  const key = secret.trim()
  if (!key) return null
  const prefix = environment === 'production' ? 'xnd_production_' : 'xnd_development_'
  return key.startsWith(prefix) ? null : `Secret key mode ${environment} diawali ${prefix}`
}
