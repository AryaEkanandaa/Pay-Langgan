import { useEffect, useState } from 'react'
import { Outlet, useLocation } from 'react-router-dom'
import { ChevronLeft, ChevronRight, Menu } from 'lucide-react'
import Logo from '../ui/Logo'
import { useAuth } from '../../context/AuthContext'
import { NavNotificationsContext, useNavNotifications } from '../../hooks/useNavNotifications'
import DashboardSidebar from './DashboardSidebar'
import { NoticeMessage } from '../ui/ErrorMessage'
import PlatformAccessBanner from './PlatformAccessBanner'

const COLLAPSED_KEY = 'paylanggan_sidebar_collapsed'

export default function DashboardLayout() {
  const { auth } = useAuth()
  const location = useLocation()
  const role = auth?.user.role
  const notifications = useNavNotifications(auth?.token, role === 'admin' || role === 'finance')
  const { approvals, activity, webhooks } = notifications.counts
  const notificationTotal = approvals + activity + webhooks
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem(COLLAPSED_KEY) === '1')
  const [drawerOpen, setDrawerOpen] = useState(false)

  useEffect(() => {
    localStorage.setItem(COLLAPSED_KEY, collapsed ? '1' : '0')
  }, [collapsed])

  // Close the mobile drawer after navigating.
  useEffect(() => {
    setDrawerOpen(false)
  }, [location.pathname])

  useEffect(() => {
    if (!drawerOpen) return
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setDrawerOpen(false)
    }
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    document.addEventListener('keydown', onKey)
    return () => {
      document.body.style.overflow = previousOverflow
      document.removeEventListener('keydown', onKey)
    }
  }, [drawerOpen])

  return (
    <NavNotificationsContext.Provider value={notifications}>
    <div className="flex min-h-screen">
      <a
        href="#konten-utama"
        onClick={(event) => { event.preventDefault(); document.getElementById('konten-utama')?.focus() }}
        className="sr-only rounded-[8px] bg-brand text-[14px] font-semibold text-white focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-[70] focus:px-4 focus:py-2"
      >
        Langsung ke konten utama
      </a>
      <aside
        className={`doc-surface doc-line sticky top-0 z-30 hidden h-screen shrink-0 border-r transition-[width] duration-200 motion-reduce:transition-none md:block ${
          collapsed ? 'w-[88px]' : 'w-60'
        }`}
      >
        <DashboardSidebar pathname={location.pathname} collapsed={collapsed} counts={notifications.counts} />
        {/* Sits on the sidebar's right edge, level with the logo. */}
        <button
          type="button"
          onClick={() => setCollapsed((value) => !value)}
          aria-expanded={!collapsed}
          aria-label={collapsed ? 'Lebarkan menu' : 'Ciutkan menu'}
          title={collapsed ? 'Lebarkan menu' : 'Ciutkan menu'}
          className="doc-surface doc-line absolute -right-3 top-[28px] z-10 flex size-6 items-center justify-center rounded-full border text-muted shadow-sm transition-colors hover:border-brand hover:text-brand focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand dark:hover:text-indigo-200"
        >
          {collapsed ? <ChevronRight size={14} strokeWidth={2.5} aria-hidden="true" /> : <ChevronLeft size={14} strokeWidth={2.5} aria-hidden="true" />}
        </button>
      </aside>

      {drawerOpen && (
        <div className="fixed inset-0 z-50 md:hidden" role="dialog" aria-modal="true" aria-label="Menu dashboard">
          <button type="button" aria-label="Tutup menu" className="absolute inset-0 bg-[#0b0d17]/45" onClick={() => setDrawerOpen(false)} />
          <aside className="doc-surface absolute inset-y-0 left-0 w-[280px] max-w-[85vw] shadow-xl">
            <DashboardSidebar
              pathname={location.pathname}
              collapsed={false}
              counts={notifications.counts}
              onClose={() => setDrawerOpen(false)}
            />
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="doc-surface doc-line sticky top-0 z-40 flex items-center gap-3 border-b px-4 py-3 md:hidden">
          <button
            type="button"
            onClick={() => setDrawerOpen(true)}
            aria-label="Buka menu"
            aria-expanded={drawerOpen}
            className="relative flex size-10 items-center justify-center rounded-[8px] text-ink hover:bg-canvas focus-visible:outline-2 focus-visible:outline-brand"
          >
            <Menu size={20} />
            {notificationTotal > 0 && <span className="absolute right-2 top-2 size-2 rounded-full bg-[#e11d48]" aria-hidden="true" />}
          </button>
          <Logo />
        </header>

        <main id="konten-utama" tabIndex={-1} className={`flex-1 py-8 focus:outline-none md:py-10 ${['/dashboard', '/dashboard/integrasi', '/dashboard/pengaturan', '/dashboard/pengaturan/payment-gateway'].includes(location.pathname) ? 'px-6 min-[900px]:px-10' : 'px-5 md:px-10'}`}>
          {(location.state as { accessDenied?: boolean } | null)?.accessDenied && (
            <NoticeMessage className="mb-6" message="Halaman yang Anda buka tidak tersedia untuk peran Anda, jadi Anda diarahkan ke sini." />
          )}
          <PlatformAccessBanner token={auth?.token} role={auth?.user.role}>
            <Outlet />
          </PlatformAccessBanner>
        </main>
      </div>
    </div>
    </NavNotificationsContext.Provider>
  )
}
