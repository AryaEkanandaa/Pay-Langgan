/** The sidebar's numbers, per kind. */
export interface NavCounts {
  approvals: number
  activity: number
  webhooks: number
}

export type NavBadgeKey = keyof NavCounts

export interface NavLinkItem {
  to: string
  allowedRoles: string[]
  badge?: NavBadgeKey
  /** Sub-menu links. An item with children opens a dropdown instead of navigating. */
  children?: NavLinkItem[]
}

/** The number beside a menu item: its own, or for a dropdown the sum of its links. */
export function navBadgeCount(item: NavLinkItem, counts: NavCounts): number {
  if (item.children) return item.children.reduce((sum, child) => sum + navBadgeCount(child, counts), 0)
  return item.badge ? counts[item.badge] : 0
}

export interface NavSection<T extends NavLinkItem> {
  /** Null for the top group, which has no heading. */
  label: string | null
  items: T[]
}

/** Sections with only the items the role may open; empty sections are dropped. */
export function sectionsForRole<T extends NavLinkItem>(sections: NavSection<T>[], role: string | undefined): NavSection<T>[] {
  if (!role) return []
  const allowed = <I extends NavLinkItem>(item: I) => item.allowedRoles.includes(role)
  return sections
    .map((section) => ({
      ...section,
      items: section.items
        .filter(allowed)
        .map((item) => (item.children ? { ...item, children: item.children.filter(allowed) } : item))
        .filter((item) => !item.children || item.children.length > 0),
    }))
    .filter((section) => section.items.length > 0)
}

/** Every link in the menu, sub-menu links included, for activeNavPath. */
export function navPaths(sections: NavSection<NavLinkItem>[]): string[] {
  return sections.flatMap((section) => section.items.flatMap((item) => (item.children ? item.children.map((child) => child.to) : [item.to])))
}

/** Whether the active link is this item or one of its sub-menu links. */
export function navItemContains(item: NavLinkItem, active: string | null): boolean {
  if (active === null) return false
  return item.children ? item.children.some((child) => child.to === active) : item.to === active
}

/**
 * The menu link to highlight for a path: the longest link that is the path or
 * a parent of it, so /dashboard/pengaturan/invoice lights "Tampilan invoice"
 * and not "Bisnis" (/dashboard/pengaturan).
 */
export function activeNavPath(paths: string[], pathname: string): string | null {
  const path = pathname.length > 1 ? pathname.replace(/\/+$/, '') : pathname
  let best: string | null = null
  for (const to of paths) {
    const matches = path === to || path.startsWith(`${to}/`)
    if (matches && (best === null || to.length > best.length)) best = to
  }
  return best
}

/** Up to two initials for an avatar, e.g. "Arya Ekananda" -> "AE". */
export function initials(name: string | undefined): string {
  const words = (name ?? '').trim().split(/\s+/).filter(Boolean)
  if (words.length === 0) return '?'
  const letters = words.length === 1 ? words[0].slice(0, 2) : words[0][0] + words[words.length - 1][0]
  return letters.toUpperCase()
}

/** Token of a checkout link such as https://app/checkout/abc?x=1, or null for anything else. */
export function checkoutTokenFromUrl(url: string): string | null {
  return /^https?:\/\/[^/?#]+\/checkout\/([A-Za-z0-9_-]+)(?:[?#]|$)/.exec(url)?.[1] ?? null
}

/**
 * Where to go after signing in: the dashboard page the user was sent away
 * from, or /dashboard. Only dashboard paths are accepted, so a crafted
 * location state cannot send the user elsewhere.
 */
export function returnPathAfterLogin(from: unknown): string {
  if (!from || typeof from !== 'object') return '/dashboard'
  const { pathname, search, hash } = from as { pathname?: unknown; search?: unknown; hash?: unknown }
  if (typeof pathname !== 'string' || !/^\/dashboard(?:\/[A-Za-z0-9_\-/]*)?$/.test(pathname) || pathname.includes('//')) return '/dashboard'
  const query = typeof search === 'string' && search.startsWith('?') ? search : ''
  const fragment = typeof hash === 'string' && hash.startsWith('#') ? hash : ''
  return pathname + query + fragment
}
