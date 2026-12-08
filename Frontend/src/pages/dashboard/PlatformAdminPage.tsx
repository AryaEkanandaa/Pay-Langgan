import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Download } from 'lucide-react'
import ChartCard from '../../components/dashboard/ChartCard'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import KpiCard from '../../components/dashboard/KpiCard'
import SummaryChart from '../../components/dashboard/SummaryChart'
import ErrorMessage from '../../components/ui/ErrorMessage'
import GlassPanel from '../../components/ui/GlassPanel'
import Skeleton from '../../components/ui/Skeleton'
import StatusStamp from '../../components/ui/StatusStamp'
import SubmitButton from '../../components/ui/SubmitButton'
import { useAuth } from '../../context/AuthContext'
import { ApiError, getAdminOverview, getPlatformDashboardSummary, type AdminOverview } from '../../lib/api'
import { formatCurrency, formatDate } from '../../lib/format'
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
    <DashboardPageHeader
      title="Ringkasan platform"
      description="Bisnis yang memakai PayLanggan dan tagihan langganan mereka."
      className="mb-0"
      actions={<SubmitButton type="button" onClick={() => void exportPdf()} disabled={loading || exporting || !overview}><Download size={16} aria-hidden="true" />{exporting ? 'Menyiapkan PDF...' : 'Ekspor PDF'}</SubmitButton>}
    />
    <ErrorMessage message={error} />

    <section aria-label="Kondisi platform" className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <KpiCard label="Bisnis terdaftar" caption={`${count(overview?.new_businesses_this_month) ?? 0} baru bulan ini`} value={count(overview?.businesses)} loading={loading} />
      <KpiCard label="Langganan aktif" caption={`${count(overview?.trialing_subscriptions) ?? 0} masa coba, ${count(overview?.cancelled_subscriptions) ?? 0} sudah berhenti`} value={count(overview?.active_subscriptions)} loading={loading} />
      <KpiCard label="MRR platform" caption="Langganan aktif yang ditagih lagi bulan depan" value={overview ? formatCurrency(overview.mrr) : undefined} loading={loading} />
      <KpiCard label="Pendapatan bulan ini" caption="Tagihan platform yang lunas" value={overview ? formatCurrency(overview.revenue_this_month) : undefined} loading={loading} />
      <KpiCard label="Bisnis menunggak" caption={`Masa tenggang; ${count(overview?.inactive_subscriptions) ?? 0} sudah tidak aktif`} value={count(overview?.past_due_subscriptions)} loading={loading} />
      <KpiCard label="Belum dibayar" caption="Total tagihan platform menunggu" value={overview ? formatCurrency(overview.outstanding_amount) : undefined} loading={loading} />
      <KpiCard label="Debit otomatis gagal" caption="Kegagalan bulan ini" value={count(overview?.failed_autopay_this_month)} loading={loading} />
      <KpiCard label="Bisnis ditangguhkan" caption="Tidak bisa masuk dan menagih" value={count(overview?.suspended_businesses)} loading={loading} />
    </section>

    <div className="grid gap-5 xl:grid-cols-2">
      <ChartCard title="Pendapatan platform" caption="12 bulan terakhir, dari tagihan yang lunas" total={overview ? formatCurrency(overview.series.reduce((sum, point) => sum + point.revenue, 0)) : undefined} loading={loading}>
        <SummaryChart points={revenuePoints} money legend="Pendapatan platform per bulan" />
      </ChartCard>
      <ChartCard title="Bisnis baru" caption="Pendaftaran per bulan, 12 bulan terakhir" total={overview ? count(overview.series.reduce((sum, point) => sum + point.new_businesses, 0)) : undefined} loading={loading}>
        <SummaryChart points={signupPoints} legend="Bisnis baru per bulan" />
      </ChartCard>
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
