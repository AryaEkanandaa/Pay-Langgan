import { useEffect, useState, type ReactNode } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { getPlatformAccess, PLATFORM_INACTIVE_EVENT, type PlatformAccessState } from '../../lib/api'
import { accessBanner, isReadOnly, platformAccess } from '../../lib/platformAccess'
import { PlatformReadOnlyContext } from '../../context/PlatformAccessContext'
import { buttonClass } from '../ui/buttonStyles'
import Modal from '../ui/Modal'

const PAY_PATH = '/dashboard/bayar-paylanggan'

const toneClass = {
  info: 'border-brand/30 bg-brand/5 text-ink dark:border-blue-400/30 dark:bg-blue-500/10',
  warning: 'border-waiting/40 bg-waiting/10 text-ink dark:border-amber-400/30 dark:bg-amber-500/10',
  danger: 'border-void/40 bg-void/5 text-ink dark:border-red-400/30 dark:bg-red-500/10',
} as const

/**
 * Trial, grace or inactive notice above every dashboard page, the dialog
 * shown when the server refuses a change because the account is inactive,
 * and the read-only flag the page's buttons use.
 */
export default function PlatformAccessBanner({ token, role, children }: { token: string | undefined; role: string | undefined; children: ReactNode }) {
  const location = useLocation()
  const [state, setState] = useState<PlatformAccessState | null>(null)
  const [refused, setRefused] = useState(false)
  const tenant = Boolean(token) && role !== 'super_admin'
  const isAdmin = role === 'admin'

  // Reload on every page change so the banner disappears right after paying.
  useEffect(() => {
    if (!tenant || !token) { setState(null); return }
    let cancelled = false
    getPlatformAccess(token).then((next) => { if (!cancelled) setState(next) }).catch(() => { /* keep the last state */ })
    return () => { cancelled = true }
  }, [tenant, token, location.pathname])

  useEffect(() => {
    if (!tenant) return
    const onInactive = () => {
      setRefused(true)
      setState((current) => ({ trial_ends_at: null, grace_ends_at: null, ...current, status: 'inactive' }))
    }
    window.addEventListener(PLATFORM_INACTIVE_EVENT, onInactive)
    return () => window.removeEventListener(PLATFORM_INACTIVE_EVENT, onInactive)
  }, [tenant])

  const access = platformAccess(state)
  const banner = accessBanner(access, isAdmin)
  // The welcome page already explains the trial.
  const onPayPage = location.pathname === PAY_PATH || location.pathname === '/dashboard/mulai'

  return (
    <PlatformReadOnlyContext.Provider value={isReadOnly(access)}>
      {banner && !onPayPage && (
        <div role={banner.tone === 'info' ? 'status' : 'alert'} className={`mb-6 flex flex-col gap-3 rounded-[12px] border px-4 py-3 text-[14px] sm:flex-row sm:items-center sm:justify-between ${toneClass[banner.tone]}`}>
          <p>{banner.text}</p>
          {isAdmin && (
            <Link to={PAY_PATH} className={buttonClass(banner.tone === 'info' ? 'secondary' : 'primary', 'h-9 shrink-0 px-4')}>
              {banner.action}
            </Link>
          )}
        </div>
      )}
      <Modal open={refused} onClose={() => setRefused(false)} title="Akun PayLanggan tidak aktif">
        <p className="text-[14px] text-muted">
          Perubahan tidak disimpan. Selama akun tidak aktif, data hanya bisa dilihat dan pelanggan Anda tetap bisa membayar invoice yang sudah terbit.
          {isAdmin ? ' Bayar langganan PayLanggan untuk mengaktifkannya lagi.' : ' Minta admin bisnis Anda untuk membayar langganan PayLanggan.'}
        </p>
        <div className="mt-6 flex flex-wrap justify-end gap-3">
          <button type="button" className={buttonClass('secondary')} onClick={() => setRefused(false)}>Tutup</button>
          {isAdmin && (
            <Link to={PAY_PATH} className={buttonClass('primary')} onClick={() => setRefused(false)}>Bayar sekarang</Link>
          )}
        </div>
      </Modal>
      {children}
    </PlatformReadOnlyContext.Provider>
  )
}
