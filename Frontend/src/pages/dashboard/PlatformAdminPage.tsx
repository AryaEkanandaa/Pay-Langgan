import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { AlertCircle, Ban, Building2, CreditCard, Download, Repeat, Wallet, XCircle } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import StatCard from '../../components/dashboard/StatCard'
import SummaryChart from '../../components/dashboard/SummaryChart'
import { formatDate } from '../../components/platform/AdminTable'
import GlassPanel from '../../components/ui/GlassPanel'
import Skeleton from '../../components/ui/Skeleton'
import StatusStamp from '../../components/ui/StatusStamp'
import { useAuth } from '../../context/AuthContext'
import { ApiError, getAdminOverview, getPlatformDashboardSummary, type AdminOverview } from '../../lib/api'
import { formatCurrency } from '../../lib/format'
import { attentionLabels, monthLabel } from '../../lib/platformAdmin'
import { exportPlatformReportPdf } from '../../lib/reportPdf'

const attentionLinks: Record<string, string> = {
  past_due: '?tab=tagihan',
  invoice_stuck: '?tab=tagihan',
  charge_review: '',
  checkout_failed: '',
}

/** Super Admin home: the state of PayLanggan as a business. */
export default function PlatformAdminPage() {
  const { auth } = useAuth()
  const [overview, setOverview] = useState<AdminOverview | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [exporting, setExporting] = useState(false)

  useEffect(() => {
    if (!auth?.token) return
    const controller = new AbortController()
    setLoading(true)
    getAdminOverview(auth.token, controller.signal)
      .then(setOverview)
      .catch(err => { if (!controller.signal.aborted) setError(err instanceof ApiError ? err.message : 'Gagal memuat ringkasan platform.') })
      .finally(() => setLoading(false))
    return () => controller.abort()
  }, [auth?.token])

  async function exportPdf() {
    if (!auth?.token) return
    setExporting(true)
    setError(null)
    try {
      await exportPlatformReportPdf(await getPlatformDashboardSummary(auth.token))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal mengunduh laporan PDF.')
    } finally {
      setExporting(false)
    }
  }

  const count = (value: number | undefined) => value?.toLocaleString('id-ID')
  const revenuePoints = (overview?.series ?? []).map(point => ({ date: point.month, value: point.revenue, label: monthLabel(point.month) }))
  const signupPoints = (overview?.series ?? []).map(point => ({ date: point.month, value: point.new_businesses, label: monthLabel(point.month) }))

  return <div className="space-y-6">
    <div className="flex flex-wrap items-start justify-between gap-4">
      <DashboardPageHeader title="Ringkasan platform" description="Bisnis yang memakai PayLanggan dan tagihan langganan mereka." className="mb-0" />
      <button type="button" onClick={() => void exportPdf()} disabled={loading || exporting || !overview} className="inline-flex items-center gap-2 rounded-[8px] bg-brand px-4 py-2 text-[13px] font-semibold text-white disabled:cursor-not-allowed disabled:opacity-50">
        <Download size={16} />{exporting ? 'Menyiapkan PDF...' : 'Ekspor PDF'}
      </button>
    </div>
    {error && <p role="alert" className="text-sm text-red-600">{error}</p>}

    <div className="grid gap-5 sm:grid-cols-2 xl:grid-cols-4">
      <StatCard icon={Building2} label="Bisnis terdaftar" caption={`${count(overview?.new_businesses_this_month) ?? 0} baru bulan ini`} value={count(overview?.businesses)} isLoading={loading} />
      <StatCard icon={Repeat} label="Langganan aktif" caption={`${count(overview?.cancelled_subscriptions) ?? 0} sudah berhenti`} value={count(overview?.active_subscriptions)} isLoading={loading} />
      <StatCard icon={Wallet} label="MRR platform" caption="Langganan aktif yang diperpanjang otomatis" value={overview ? formatCurrency(overview.mrr) : undefined} isLoading={loading} />
      <StatCard icon={CreditCard} label="Pendapatan bulan ini" caption="Tagihan platform yang lunas" value={overview ? formatCurrency(overview.revenue_this_month) : undefined} isLoading={loading} />
      <StatCard icon={AlertCircle} label="Bisnis menunggak" caption="Langganan lewat masa bayar" value={count(overview?.past_due_subscriptions)} isLoading={loading} />
      <StatCard icon={CreditCard} label="Belum dibayar" caption="Total tagihan platform menunggu" value={overview ? formatCurrency(overview.outstanding_amount) : undefined} isLoading={loading} />
      <StatCard icon={XCircle} label="Debit otomatis gagal" caption="Kegagalan bulan ini" value={count(overview?.failed_autopay_this_month)} isLoading={loading} />
      <StatCard icon={Ban} label="Bisnis ditangguhkan" caption="Tidak bisa masuk dan menagih" value={count(overview?.suspended_businesses)} isLoading={loading} />
    </div>

    <div className="grid gap-5 xl:grid-cols-2">
      <GlassPanel className="flex flex-col">
        <h2 className="text-[15px] font-semibold text-ink">Pendapatan platform</h2>
        <p className="mb-2 text-[12px] text-body">12 bulan terakhir, dari tagihan yang lunas</p>
        {loading ? <Skeleton className="h-[240px] w-full" /> : <SummaryChart points={revenuePoints} money legend="Pendapatan platform per bulan" />}
      </GlassPanel>
      <GlassPanel className="flex flex-col">
        <h2 className="text-[15px] font-semibold text-ink">Bisnis baru</h2>
        <p className="mb-2 text-[12px] text-body">Pendaftaran per bulan, 12 bulan terakhir</p>
        {loading ? <Skeleton className="h-[240px] w-full" /> : <SummaryChart points={signupPoints} legend="Bisnis baru per bulan" />}
      </GlassPanel>
    </div>

    <GlassPanel>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="text-[15px] font-semibold text-ink">Perlu perhatian</h2>
        <Link to="/dashboard/platform/kesehatan" className="text-[13px] font-semibold text-brand hover:underline dark:text-blue-300">Buka kesehatan sistem</Link>
      </div>
      {loading ? (
        <div className="mt-3 space-y-3">{Array.from({ length: 3 }, (_, index) => <Skeleton key={index} className="h-4 w-full" />)}</div>
      ) : overview && overview.attention.length > 0 ? (
        <ul className="mt-2">
          {overview.attention.map(item => (
            <li key={`${item.kind}-${item.entity_id}`} className="doc-line flex flex-wrap items-center justify-between gap-x-4 gap-y-1 border-b py-3 last:border-0">
              <div className="min-w-0">
                <p className="text-[14px] text-ink">
                  <Link to={item.kind === 'charge_review' || item.kind === 'checkout_failed' ? '/dashboard/platform/pembayaran' : `/dashboard/platform/bisnis/${item.business_id}${attentionLinks[item.kind]}`} className="font-semibold hover:text-brand hover:underline">{item.business_name}</Link>
                  <span className="text-body"> · {item.detail}</span>
                </p>
              </div>
              <span className="flex shrink-0 items-center gap-3 text-[12px] text-body">
                <StatusStamp tone={item.kind === 'past_due' ? 'void' : 'waiting'}>{attentionLabels[item.kind]}</StatusStamp>
                {formatDate(item.at, true)}
              </span>
            </li>
          ))}
        </ul>
      ) : <p className="mt-2 text-[13px] text-body">Tidak ada yang perlu ditindaklanjuti. Semua tagihan dan autopay berjalan normal.</p>}
    </GlassPanel>
  </div>
}
