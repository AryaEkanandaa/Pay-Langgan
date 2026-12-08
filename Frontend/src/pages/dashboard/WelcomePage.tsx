import { useEffect, useState } from 'react'
import { Link, Navigate, useLocation } from 'react-router-dom'
import { CalendarClock, CreditCard, Sparkles } from 'lucide-react'
import GlassPanel from '../../components/ui/GlassPanel'
import { buttonClass } from '../../components/ui/buttonStyles'
import { useAuth } from '../../context/AuthContext'
import { getPlatformAccess, type PlatformAccessState } from '../../lib/api'
import { formatDate } from '../../lib/format'
import { daysLeft } from '../../lib/platformAccess'

/**
 * Shown once, right after a business registers: the trial has started.
 * Opened any other way it goes to the dashboard.
 */
export default function WelcomePage() {
  const welcome = (useLocation().state as { welcome?: boolean } | null)?.welcome === true
  const { auth } = useAuth()
  const token = auth?.token
  const [access, setAccess] = useState<PlatformAccessState | null>(null)

  useEffect(() => {
    if (!token) return
    let cancelled = false
    getPlatformAccess(token).then((next) => { if (!cancelled) setAccess(next) }).catch(() => { /* the page works without it */ })
    return () => { cancelled = true }
  }, [token])

  if (!welcome) return <Navigate to="/dashboard" replace />
  const endsAt = access?.status === 'trialing' ? access.trial_ends_at : null
  const days = endsAt ? daysLeft(endsAt) : 7

  return (
    <div className="mx-auto max-w-2xl">
      <GlassPanel className="p-8">
        <span className="flex size-11 items-center justify-center rounded-[12px] bg-brand/10 text-brand dark:bg-blue-500/15 dark:text-blue-300">
          <Sparkles size={22} aria-hidden="true" />
        </span>
        <h1 className="mt-5 font-display text-[26px] font-bold text-ink">Masa coba {days} hari Anda sudah dimulai</h1>
        <p className="mt-2 text-[15px] leading-7 text-body">
          Semua fitur PayLanggan terbuka tanpa kartu. Susun katalog, tambahkan pelanggan, dan terima pembayaran pertama Anda.
        </p>
        <ul className="mt-6 space-y-3 text-[14px] text-body">
          <li className="flex gap-3">
            <CalendarClock size={18} className="mt-0.5 shrink-0 text-brand dark:text-blue-300" aria-hidden="true" />
            <span>{endsAt ? `Masa coba berakhir ${formatDate(endsAt)}.` : 'Masa coba berlaku 7 hari sejak pendaftaran.'} Setelah itu tagihan pertama terbit dan akun tetap bisa dipakai penuh selama 8 hari masa tenggang sambil menunggu pembayaran.</span>
          </li>
          <li className="flex gap-3">
            <CreditCard size={18} className="mt-0.5 shrink-0 text-brand dark:text-blue-300" aria-hidden="true" />
            <span>Membayar sekarang tidak menghilangkan sisa hari coba: periode berbayar pertama dimulai saat masa coba berakhir.</span>
          </li>
        </ul>
        <div className="mt-8 flex flex-wrap gap-3">
          <Link to="/dashboard/bayar-paylanggan" className={buttonClass('primary')}>Bayar sekarang</Link>
          <Link to="/dashboard" className={buttonClass('secondary')}>Mulai pakai</Link>
        </div>
      </GlassPanel>
    </div>
  )
}
