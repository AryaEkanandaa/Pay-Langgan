import { useState, type FocusEvent, type MouseEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Link } from 'react-router-dom'
import { ArrowRight, LogOut, Moon, PanelLeftClose, PanelLeftOpen, Sun, X } from 'lucide-react'
import logo from '../../assets/logo_paylanggan.png'
import { dashboardNavSections } from '../../data/dashboardNav'
import { useAuth } from '../../context/AuthContext'
import { useTheme } from '../../context/ThemeContext'
import { activeNavPath, initials, sectionsForRole } from '../../lib/navigation'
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
  /** Desktop only: the "Ciutkan" row. */
  onToggleCollapsed?: () => void
  /** Mobile drawer only: the close button. */
  onClose?: () => void
}

interface Tooltip {
  label: string
  top: number
  left: number
}

const rowBase =
  'relative flex h-10 w-full items-center rounded-[8px] text-[14px] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-brand'
const rowIdle = 'text-body hover:bg-canvas hover:text-ink'
const rowActive = 'bg-brand/10 text-brand dark:bg-brand/30 dark:text-indigo-100'

/** The dashboard menu: wide (240px) with labels, or narrow (88px) with tooltips. */
export default function DashboardSidebar({ pathname, collapsed, webhookCount, onToggleCollapsed, onClose }: DashboardSidebarProps) {
  const { auth } = useAuth()
  const [logoutOpen, setLogoutOpen] = useState(false)
  const { theme, toggleTheme } = useTheme()
  const role = auth?.user.role
  const sections = sectionsForRole(dashboardNavSections, role)
  const active = activeNavPath(sections.flatMap((section) => section.items.map((item) => item.to)), pathname)
  const [tooltip, setTooltip] = useState<Tooltip | null>(null)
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

      <nav aria-label="Menu dashboard" className="-mx-1 mt-6 flex-1 overflow-y-auto px-1 pb-2" onScroll={() => setTooltip(null)}>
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

        {onToggleCollapsed && (
          <button
            type="button"
            onClick={() => {
              setTooltip(null)
              onToggleCollapsed()
            }}
            aria-expanded={!collapsed}
            aria-label={collapsed ? 'Lebarkan menu' : 'Ciutkan menu'}
            className={`${rowBase} ${rowPadding} h-9 text-[13px] text-muted hover:bg-canvas hover:text-ink`}
            {...tip('Lebarkan menu')}
          >
            {collapsed ? <PanelLeftOpen size={18} aria-hidden="true" /> : <PanelLeftClose size={18} aria-hidden="true" />}
            {!collapsed && <span>Ciutkan</span>}
          </button>
        )}
      </div>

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
