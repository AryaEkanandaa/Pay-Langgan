import { describe, expect, it } from 'vitest'
import { activeNavPath, initials, sectionsForRole } from '../navigation'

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
