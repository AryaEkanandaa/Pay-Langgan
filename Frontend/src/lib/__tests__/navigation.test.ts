import { describe, expect, it } from 'vitest'
import { dashboardNavSections } from '../../data/dashboardNav'
import { activeNavPath, checkoutTokenFromUrl, initials, navBadgeCount, navItemContains, navPaths, returnPathAfterLogin, sectionsForRole, type NavLinkItem, type NavSection } from '../navigation'

const sections: NavSection<NavLinkItem>[] = [
  { label: null, items: [{ to: '/dashboard', allowedRoles: ['admin', 'sales'] }] },
  { label: 'Pengaturan', items: [{ to: '/dashboard/pengaturan', allowedRoles: ['admin'] }] },
]

const catalog = {
  to: '/dashboard/katalog',
  allowedRoles: ['admin', 'sales'],
  children: [
    { to: '/dashboard/katalog', allowedRoles: ['admin', 'sales'] },
    { to: '/dashboard/katalog/plan', allowedRoles: ['admin', 'sales'] },
    { to: '/dashboard/katalog/rahasia', allowedRoles: ['admin'] },
  ],
}
const withCatalog = [...sections, { label: 'Produk', items: [catalog] }]

describe('sectionsForRole', () => {
  it('drops items and empty sections the role cannot open', () => {
    expect(sectionsForRole(sections, 'sales').map((section) => section.label)).toEqual([null])
    expect(sectionsForRole(sections, 'admin')).toHaveLength(2)
    expect(sectionsForRole(sections, undefined)).toEqual([])
  })

  it('filters sub-menu links by role and drops a dropdown left with none', () => {
    const forSales = sectionsForRole(withCatalog, 'sales')
    expect(forSales[1].items[0].children?.map((child) => child.to)).toEqual(['/dashboard/katalog', '/dashboard/katalog/plan'])
    const noChildren = [{ label: 'Produk', items: [{ ...catalog, children: [{ to: '/x', allowedRoles: ['admin'] }] }] }]
    expect(sectionsForRole(noChildren, 'sales')).toEqual([])
  })
})

describe('navPaths and navItemContains', () => {
  it('lists sub-menu links instead of the dropdown itself', () => {
    expect(navPaths(sectionsForRole(withCatalog, 'sales'))).toEqual(['/dashboard', '/dashboard/katalog', '/dashboard/katalog/plan'])
  })

  it('finds the page a dropdown holds, with the longest matching link', () => {
    const paths = navPaths(sectionsForRole(withCatalog, 'admin'))
    expect(activeNavPath(paths, '/dashboard/katalog/plan')).toBe('/dashboard/katalog/plan')
    expect(activeNavPath(paths, '/dashboard/katalog')).toBe('/dashboard/katalog')
    expect(navItemContains(catalog, '/dashboard/katalog/plan')).toBe(true)
    expect(navItemContains(catalog, '/dashboard/kupon')).toBe(false)
    expect(navItemContains(catalog, null)).toBe(false)
    expect(navItemContains({ to: '/dashboard/kupon', allowedRoles: [] }, '/dashboard/kupon')).toBe(true)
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

describe('navBadgeCount', () => {
  const counts = { approvals: 2, activity: 3, webhooks: 4 }

  it('shows an item its own number and a dropdown the sum of its links', () => {
    expect(navBadgeCount({ to: '/a', allowedRoles: [], badge: 'activity' }, counts)).toBe(3)
    expect(navBadgeCount({ to: '/a', allowedRoles: [] }, counts)).toBe(0)
    expect(navBadgeCount({
      to: '/n',
      allowedRoles: [],
      children: [
        { to: '/p', allowedRoles: [], badge: 'approvals' },
        { to: '/w', allowedRoles: [], badge: 'webhooks' },
        { to: '/x', allowedRoles: [] },
      ],
    }, counts)).toBe(6)
  })
})

describe('dashboard menu', () => {
  const labels = (role: string) =>
    sectionsForRole(dashboardNavSections, role).flatMap((section) =>
      section.items.map((item) => (item.children ? `${item.label}: ${item.children.map((child) => child.label).join(', ')}` : item.label)),
    )

  it('groups notifications and business settings for admins', () => {
    const admin = labels('admin')
    expect(admin).toContain('Notifikasi: Persetujuan, Aktivitas, Webhook logs')
    expect(admin).toContain('Pengaturan bisnis: Umum, Payment gateway, Tampilan invoice, Integrasi website')
    expect(admin).not.toContain('Persetujuan')
    expect(admin).not.toContain('Aktivitas')
  })

  it('keeps single items for sales and finance', () => {
    expect(labels('sales')).toContain('Persetujuan')
    expect(labels('sales').some((label) => label.startsWith('Notifikasi'))).toBe(false)
    const finance = labels('finance')
    expect(finance).toContain('Aktivitas')
    expect(finance.some((label) => label.startsWith('Notifikasi') || label.startsWith('Pengaturan'))).toBe(false)
  })

  it('lights the deepest settings page, not Umum', () => {
    const paths = navPaths(sectionsForRole(dashboardNavSections, 'admin'))
    expect(activeNavPath(paths, '/dashboard/pengaturan/invoice')).toBe('/dashboard/pengaturan/invoice')
    expect(activeNavPath(paths, '/dashboard/pengaturan')).toBe('/dashboard/pengaturan')
  })
})
