import { useEffect, useRef, useState, type FocusEvent, type MouseEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Link } from 'react-router-dom'
import { ArrowRight, ChevronDown, LogOut, Moon, Sun, X } from 'lucide-react'
import logo from '../../assets/logo_paylanggan.png'
import { dashboardNavSections, type DashboardNavItem } from '../../data/dashboardNav'
import { useAuth } from '../../context/AuthContext'
import { useTheme } from '../../context/ThemeContext'
import { activeNavPath, initials, navItemContains, navPaths, sectionsForRole } from '../../lib/navigation'
import NavBadge from '../ui/NavBadge'
import LogoutDialog from './LogoutDialog'

const TIP_KEY = 'paylanggan_sidebar_tip_dismissed'

const roleLabels: Record<string, string> = {
  admin: 'Admin',
  sales: 'Sales',
  finance: 'Finance',
  super_admin: 'Super admin',
}

interface DashboardSidebarProps {
  pathname: string
  collapsed: boolean
  webhookCount: number
  /** Mobile drawer only: the close button. */
  onClose?: () => void
}

interface Tooltip {
  label: string
  top: number
  left: number
}

/** The sub-menu of an item, floating beside the narrow sidebar. */
interface Flyout {
  item: DashboardNavItem
  top: number
  left: number
  /** The icon that opened it; focus goes back there on Escape. */
  trigger: HTMLElement
}

const rowBase =
  'relative flex h-10 w-full items-center rounded-[8px] text-[14px] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-brand'
const rowIdle = 'text-body hover:bg-canvas hover:text-ink'
const rowActive = 'bg-brand/10 text-brand dark:bg-brand/30 dark:text-indigo-100'

/** The dashboard menu: wide (240px) with labels, or narrow (88px) with tooltips. */
export default function DashboardSidebar({ pathname, collapsed, webhookCount, onClose }: DashboardSidebarProps) {
  const { auth } = useAuth()
  const [logoutOpen, setLogoutOpen] = useState(false)
  const { theme, toggleTheme } = useTheme()
  const role = auth?.user.role
  const sections = sectionsForRole(dashboardNavSections, role)
  const active = activeNavPath(navPaths(sections), pathname)
  const [tooltip, setTooltip] = useState<Tooltip | null>(null)
  // Dropdowns the user opened or closed; one they never touched is open while it holds the active page.
  const [openGroups, setOpenGroups] = useState<Record<string, boolean>>({})
  const [flyout, setFlyout] = useState<Flyout | null>(null)
  const flyoutRef = useRef<HTMLDivElement>(null)

  // The floating sub-menu closes on navigation, on Escape and on a click elsewhere.
  useEffect(() => setFlyout(null), [pathname, collapsed])
  useEffect(() => {
    if (!flyout) return
    flyoutRef.current?.querySelector<HTMLElement>('a')?.focus()
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      flyout.trigger.focus()
      setFlyout(null)
    }
    const onDown = (event: globalThis.MouseEvent) => {
      const target = event.target as Node
      if (!flyoutRef.current?.contains(target) && !(target instanceof Element && target.closest('[data-flyout-trigger]'))) setFlyout(null)
    }
    document.addEventListener('keydown', onKey)
    document.addEventListener('mousedown', onDown)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('mousedown', onDown)
    }
  }, [flyout])
  const [tipDismissed, setTipDismissed] = useState(() => localStorage.getItem(TIP_KEY) === '1')
  const isDark = theme === 'dark'
  const showTip = role === 'admin' && !collapsed && !tipDismissed && active !== '/dashboard/integrasi'

  // Tooltips live in a portal: the scrolling sidebar would clip them.
  const tip = (label: string) =>
    collapsed
      ? {
          onMouseEnter: (event: MouseEvent<HTMLElement>) => showTooltip(event.currentTarget, label),
          onMouseLeave: () => setTooltip(null),
          onFocus: (event: FocusEvent<HTMLElement>) => showTooltip(event.currentTarget, label),
          onBlur: () => setTooltip(null),
        }
      : {}

  function showTooltip(element: HTMLElement, label: string) {
    const box = element.getBoundingClientRect()
    setTooltip({ label, top: box.top + box.height / 2, left: box.right + 12 })
  }

  function dismissTip() {
    localStorage.setItem(TIP_KEY, '1')
    setTipDismissed(true)
  }

  const label = (text: ReactNode) => (collapsed ? <span className="sr-only">{text}</span> : <span className="truncate">{text}</span>)
  const rowPadding = collapsed ? 'justify-center px-0' : 'gap-2 px-3'

  return (
    <div className="flex h-full flex-col px-4 pb-4 pt-6">
      <div className={`flex h-8 items-center ${collapsed ? 'justify-center' : 'justify-between gap-2'}`}>
        <Link to="/dashboard" className="flex min-w-0 items-center gap-2 rounded-[8px] focus-visible:outline-2 focus-visible:outline-brand" aria-label="PayLanggan, ke ringkasan">
          <img src={logo} alt="" className="h-8 w-8 shrink-0 object-contain" />
          {!collapsed && <span className="truncate font-display text-[17px] font-bold tracking-tight text-ink">PayLanggan</span>}
        </Link>
        {onClose && (
          <button type="button" onClick={onClose} aria-label="Tutup menu" className="flex size-9 items-center justify-center rounded-[8px] text-body hover:bg-canvas hover:text-ink">
            <X size={18} />
          </button>
        )}
      </div>

      <nav aria-label="Menu dashboard" className="-mx-1 mt-6 flex-1 overflow-y-auto px-1 pb-2" onScroll={() => { setTooltip(null); setFlyout(null) }}>
        {sections.map((section, index) => (
          <div key={section.label ?? 'utama'} className={index > 0 ? 'mt-5' : ''}>
            {section.label &&
              (collapsed ? (
                <div className="mx-auto mb-2 h-px w-6 bg-border" aria-hidden="true" />
              ) : (
                <p className="mb-1.5 px-3 text-[12px] font-medium text-muted">{section.label}</p>
              ))}
            <ul className="space-y-1">
              {section.items.map((item) => {
                const Icon = item.icon
                if (item.children) {
                  const holdsActive = navItemContains(item, active)
                  const open = openGroups[item.to] ?? holdsActive
                  const submenuId = `submenu-${item.to.replace(/\W+/g, '-')}`
                  if (collapsed) {
                    const flyoutOpen = flyout?.item.to === item.to
                    return (
                      <li key={item.to}>
                        <button
                          type="button"
                          data-flyout-trigger
                          aria-expanded={flyoutOpen}
                          aria-controls={flyoutOpen ? submenuId : undefined}
                          aria-label={item.label}
                          onClick={(event) => {
                            setTooltip(null)
                            const box = event.currentTarget.getBoundingClientRect()
                            // Keep the whole sub-menu on screen when the icon sits low.
                            const top = Math.max(8, Math.min(box.top - 6, window.innerHeight - 56 - item.children!.length * 38))
                            setFlyout(flyoutOpen ? null : { item, top, left: box.right + 12, trigger: event.currentTarget })
                          }}
                          className={`${rowBase} ${rowPadding} ${holdsActive || flyoutOpen ? rowActive : rowIdle}`}
                          {...(flyoutOpen ? {} : tip(item.label))}
                        >
                          <Icon size={18} strokeWidth={holdsActive ? 2.25 : 2} className="shrink-0" aria-hidden="true" />
                        </button>
                      </li>
                    )
                  }
                  return (
                    <li key={item.to}>
                      <button
                        type="button"
                        aria-expanded={open}
                        aria-controls={submenuId}
                        onClick={() => setOpenGroups((groups) => ({ ...groups, [item.to]: !open }))}
                        className={`${rowBase} ${rowPadding} ${holdsActive ? 'text-ink hover:bg-canvas' : rowIdle}`}
                      >
                        <Icon size={18} strokeWidth={holdsActive ? 2.25 : 2} className="shrink-0" aria-hidden="true" />
                        {label(item.label)}
                        <ChevronDown size={16} aria-hidden="true" className={`ml-auto shrink-0 text-muted transition-transform motion-reduce:transition-none ${open ? 'rotate-180' : ''}`} />
                      </button>
                      {open && (
                        <ul id={submenuId} className="ml-[21px] mt-1 space-y-0.5 border-l border-border pl-2">
                          {item.children.map((child) => {
                            const childActive = child.to === active
                            return (
                              <li key={child.to}>
                                <Link
                                  to={child.to}
                                  aria-current={childActive ? 'page' : undefined}
                                  className={`${rowBase} h-9 px-3 text-[13px] ${childActive ? rowActive : rowIdle}`}
                                >
                                  <span className="truncate">{child.label}</span>
                                </Link>
                              </li>
                            )
                          })}
                        </ul>
                      )}
                    </li>
                  )
                }
                const isActive = item.to === active
                const isWebhook = item.to === '/dashboard/webhook-logs'
                return (
                  <li key={item.to}>
                    <Link
                      to={item.to}
                      aria-current={isActive ? 'page' : undefined}
                      aria-label={isWebhook ? `${item.label}, ${webhookCount} baru` : collapsed ? item.label : undefined}
                      className={`${rowBase} ${rowPadding} ${isActive ? rowActive : rowIdle}`}
                      {...tip(item.label)}
                    >
                      <Icon size={18} strokeWidth={isActive ? 2.25 : 2} className="shrink-0" aria-hidden="true" />
                      {label(item.label)}
                      {isWebhook && webhookCount > 0 && (
                        <span className={collapsed ? 'absolute right-1 top-0.5 origin-top-right scale-75' : 'ml-auto'}>
                          <NavBadge count={webhookCount} />
                        </span>
                      )}
                    </Link>
                  </li>
                )
              })}
            </ul>
          </div>
        ))}
      </nav>

      {showTip && (
        <div className="mt-3 rounded-[12px] border border-brand/15 bg-brand/5 p-3 dark:border-indigo-300/20 dark:bg-brand/15">
          <div className="flex items-start justify-between gap-2">
            <p className="text-[13px] font-semibold text-ink">Terima pembayaran di website</p>
            <button type="button" onClick={dismissTip} aria-label="Sembunyikan saran" className="-mr-1 -mt-1 flex size-6 shrink-0 items-center justify-center rounded-[6px] text-muted hover:bg-white/60 hover:text-ink dark:hover:bg-white/10">
              <X size={14} />
            </button>
          </div>
          <p className="mt-1 text-[12px] leading-snug text-body">Pasang checkout PayLanggan agar pelanggan bisa berlangganan sendiri.</p>
          <Link to="/dashboard/integrasi" className="mt-2.5 inline-flex items-center gap-1 text-[12px] font-semibold text-brand hover:underline dark:text-indigo-200">
            Pasang sekarang
            <ArrowRight size={13} aria-hidden="true" />
          </Link>
        </div>
      )}

      <div className="mt-3 space-y-1 border-t border-border pt-3">
        <button
          type="button"
          onClick={toggleTheme}
          aria-label={isDark ? 'Aktifkan mode terang' : 'Aktifkan mode gelap'}
          className={`${rowBase} ${rowPadding} ${rowIdle}`}
          {...tip(isDark ? 'Mode terang' : 'Mode gelap')}
        >
          {isDark ? <Sun size={18} className="shrink-0" aria-hidden="true" /> : <Moon size={18} className="shrink-0" aria-hidden="true" />}
          {!collapsed && (
            <>
              <span className="truncate">Mode gelap</span>
              <span aria-hidden="true" className={`ml-auto flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition-colors ${isDark ? 'bg-brand' : 'bg-ink/15'}`}>
                <span className={`size-4 rounded-full bg-white shadow-sm transition-transform ${isDark ? 'translate-x-4' : ''}`} />
              </span>
            </>
          )}
        </button>

        <div className={`flex items-center rounded-[8px] ${collapsed ? 'flex-col gap-1' : 'gap-2 px-1.5 py-1.5'}`}>
          <span
            className="flex size-9 shrink-0 items-center justify-center rounded-full bg-brand text-[12px] font-bold text-white"
            title={collapsed ? auth?.user.name : undefined}
            aria-hidden={!collapsed}
          >
            {initials(auth?.user.name)}
          </span>
          {!collapsed && (
            <span className="min-w-0 flex-1">
              <span className="block truncate text-[13px] font-semibold text-ink">{auth?.user.name}</span>
              <span className="block truncate text-[12px] text-muted">{roleLabels[role ?? ''] ?? role} · {auth?.user.email}</span>
            </span>
          )}
          <button
            type="button"
            onClick={() => setLogoutOpen(true)}
            aria-haspopup="dialog"
            aria-label="Keluar"
            className="flex size-9 shrink-0 items-center justify-center rounded-[8px] text-body transition-colors hover:bg-canvas hover:text-ink focus-visible:outline-2 focus-visible:outline-brand"
            {...tip('Keluar')}
            title={collapsed ? undefined : 'Keluar'}
          >
            <LogOut size={17} aria-hidden="true" />
          </button>
        </div>
      </div>

      {flyout &&
        createPortal(
          <div
            ref={flyoutRef}
            id={`submenu-${flyout.item.to.replace(/\W+/g, '-')}`}
            className="doc-surface doc-line fixed z-[60] min-w-[180px] rounded-[12px] border p-1.5 shadow-lg"
            style={{ top: flyout.top, left: flyout.left }}
          >
            <p className="px-3 pb-1 pt-1.5 text-[12px] font-medium text-muted">{flyout.item.label}</p>
            <ul className="space-y-0.5">
              {flyout.item.children?.map((child) => {
                const childActive = child.to === active
                return (
                  <li key={child.to}>
                    <Link
                      to={child.to}
                      aria-current={childActive ? 'page' : undefined}
                      onClick={() => setFlyout(null)}
                      className={`${rowBase} h-9 px-3 text-[13px] ${childActive ? rowActive : rowIdle}`}
                    >
                      {child.label}
                    </Link>
                  </li>
                )
              })}
            </ul>
          </div>,
          document.body,
        )}

      {tooltip &&
        createPortal(
          <div
            role="tooltip"
            className="pointer-events-none fixed z-[60] -translate-y-1/2 whitespace-nowrap rounded-[8px] bg-[#1c2430] px-2.5 py-1.5 text-[12px] font-medium text-[#f8fafc] shadow-lg dark:bg-[#eef2ff] dark:text-[#10151f]"
            style={{ top: tooltip.top, left: tooltip.left }}
          >
            {tooltip.label}
          </div>,
          document.body,
        )}
      <LogoutDialog open={logoutOpen} onClose={() => setLogoutOpen(false)} />
    </div>
  )
}
