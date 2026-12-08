import { describe, expect, it } from 'vitest'
import { gatewaySourceLabel, validTOTPCode, xenditKeyModeHint } from '../platformGateway'

describe('platform gateway helpers', () => {
  it('names where the Xendit key comes from', () => {
    expect(gatewaySourceLabel({ source: 'database' })).toBe('Disimpan di konsol')
    expect(gatewaySourceLabel({ source: 'env' })).toBe('Dari .env server')
    expect(gatewaySourceLabel({ source: 'none' })).toBe('Belum diatur')
  })

  it('accepts only six-digit authenticator codes', () => {
    expect(validTOTPCode('123456')).toBe(true)
    expect(validTOTPCode(' 123456 ')).toBe(true)
    expect(validTOTPCode('12345')).toBe(false)
    expect(validTOTPCode('12345a')).toBe(false)
    expect(validTOTPCode('')).toBe(false)
  })

  it('warns when the secret key does not match the mode', () => {
    expect(xenditKeyModeHint('sandbox', '')).toBeNull()
    expect(xenditKeyModeHint('sandbox', 'xnd_development_abc')).toBeNull()
    expect(xenditKeyModeHint('production', 'xnd_production_abc')).toBeNull()
    expect(xenditKeyModeHint('production', 'xnd_development_abc')).toBe('Secret key mode production diawali xnd_production_')
    expect(xenditKeyModeHint('sandbox', 'xnd_production_abc')).toBe('Secret key mode sandbox diawali xnd_development_')
  })
})
