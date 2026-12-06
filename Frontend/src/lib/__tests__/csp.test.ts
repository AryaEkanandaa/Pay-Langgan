import { describe, expect, it } from 'vitest'
import { apiOrigin, contentSecurityPolicy } from '../csp'

function directives(policy: string) {
  return Object.fromEntries(policy.split('; ').map((part) => {
    const [name, ...sources] = part.split(' ')
    return [name, sources]
  }))
}

describe('contentSecurityPolicy', () => {
  it('allows requests to the API origin only, not its path', () => {
    const policy = directives(contentSecurityPolicy('https://api.paylanggan.example/v1/'))
    expect(policy['connect-src']).toContain('https://api.paylanggan.example')
    expect(policy['connect-src']).not.toContain('https:')
    expect(policy['img-src']).toContain('https://api.paylanggan.example')
  })

  it('never allows inline or evaluated scripts', () => {
    const policy = directives(contentSecurityPolicy('http://localhost:8080'))
    expect(policy['script-src']).not.toContain("'unsafe-inline'")
    expect(policy['script-src']).not.toContain("'unsafe-eval'")
    expect(policy['object-src']).toEqual(["'none'"])
    expect(policy['base-uri']).toEqual(["'self'"])
  })

  it('keeps the card gateways working', () => {
    const policy = directives(contentSecurityPolicy('https://api.paylanggan.example'))
    expect(policy['script-src']).toContain('https://api.midtrans.com')
    expect(policy['connect-src']).toContain('https://checkout-ui-gateway.xendit.co')
    expect(policy['frame-src']).toContain('https:')
  })

  it('has no frame-ancestors, which a meta tag cannot set', () => {
    expect(contentSecurityPolicy('https://api.paylanggan.example')).not.toContain('frame-ancestors')
  })

  it('rejects an API URL that is not http(s)', () => {
    expect(() => apiOrigin('javascript:alert(1)')).toThrow()
    expect(() => apiOrigin('api.example.com')).toThrow()
  })
})
