import { describe, expect, it } from 'vitest'
import { activeNavPath, checkoutTokenFromUrl, initials, returnPathAfterLogin, sectionsForRole } from '../navigation'

const sections = [
  { label: null, items: [{ to: '/dashboard', allowedRoles: ['admin', 'sales'] }] },
  { label: 'Pengaturan', items: [{ to: '/dashboard/pengaturan', allowedRoles: ['admin'] }] },
]

describe('sectionsForRole', () => {
  it('drops items and empty sections the role cannot open', () => {
    expect(sectionsForRole(sections, 'sales').map((section) => section.label)).toEqual([null])
    expect(sectionsForRole(sections, 'admin')).toHaveLength(2)
    expect(sectionsForRole(sections, undefined)).toEqual([])
  })
})

describe('activeNavPath', () => {
  const paths = ['/dashboard', '/dashboard/pengaturan', '/dashboard/pengaturan/invoice', '/dashboard/katalog']

  it('picks the longest matching link', () => {
    expect(activeNavPath(paths, '/dashboard/pengaturan/invoice')).toBe('/dashboard/pengaturan/invoice')
    expect(activeNavPath(paths, '/dashboard/pengaturan')).toBe('/dashboard/pengaturan')
    expect(activeNavPath(paths, '/dashboard/katalog/abc')).toBe('/dashboard/katalog')
    expect(activeNavPath(paths, '/dashboard/')).toBe('/dashboard')
  })

  it('does not match a sibling that only shares a prefix', () => {
    expect(activeNavPath(['/dashboard/kupon'], '/dashboard/kupon-lama')).toBeNull()
  })
})

describe('initials', () => {
  it('uses the first and last word', () => {
    expect(initials('Arya Budi Ekananda')).toBe('AE')
    expect(initials('toko')).toBe('TO')
    expect(initials('  ')).toBe('?')
  })
})

describe('checkoutTokenFromUrl', () => {
  it('takes the token from a checkout link on any host', () => {
    expect(checkoutTokenFromUrl('https://app.example.com/checkout/abc_DEF-1')).toBe('abc_DEF-1')
    expect(checkoutTokenFromUrl('http://localhost:5173/checkout/abc?portal=pl_site_x')).toBe('abc')
  })
  it('rejects other paths, schemes and malformed links', () => {
    expect(checkoutTokenFromUrl('https://evil.example/checkout/abc/extra')).toBeNull()
    expect(checkoutTokenFromUrl('javascript:alert(1)//checkout/abc')).toBeNull()
    expect(checkoutTokenFromUrl('https://app.example.com/portal/abc')).toBeNull()
    expect(checkoutTokenFromUrl('not a url')).toBeNull()
  })
})

describe('returnPathAfterLogin', () => {
  it('returns to the dashboard page the user was sent away from', () => {
    expect(returnPathAfterLogin({ pathname: '/dashboard/invoices', search: '?page=2', hash: '' })).toBe('/dashboard/invoices?page=2')
    expect(returnPathAfterLogin({ pathname: '/dashboard/pengaturan', search: '', hash: '#langganan-tagihan' })).toBe('/dashboard/pengaturan#langganan-tagihan')
  })
  it('falls back to /dashboard for anything outside the dashboard', () => {
    expect(returnPathAfterLogin(undefined)).toBe('/dashboard')
    expect(returnPathAfterLogin({ pathname: '//evil.example' })).toBe('/dashboard')
    expect(returnPathAfterLogin({ pathname: '/dashboard//evil.example' })).toBe('/dashboard')
    expect(returnPathAfterLogin({ pathname: '/login' })).toBe('/dashboard')
    expect(returnPathAfterLogin({ pathname: 'https://evil.example/dashboard' })).toBe('/dashboard')
  })
})
