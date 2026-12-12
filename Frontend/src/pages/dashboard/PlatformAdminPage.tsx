import { useEffect, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { CalendarDays, Download } from 'lucide-react'
import ComparisonNote from '../../components/dashboard/ComparisonNote'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import InfoPopover from '../../components/dashboard/InfoPopover'
import KpiCard from '../../components/dashboard/KpiCard'
import SummaryChart from '../../components/dashboard/SummaryChart'
import SummaryMetricCard from '../../components/dashboard/SummaryMetricCard'
import ErrorMessage from '../../components/ui/ErrorMessage'
import GlassPanel from '../../components/ui/GlassPanel'
import Skeleton from '../../components/ui/Skeleton'
import StatusStamp from '../../components/ui/StatusStamp'
import SubmitButton from '../../components/ui/SubmitButton'
import Tabs from '../../components/ui/Tabs'
import { buttonClass } from '../../components/ui/buttonStyles'
import { useAuth } from '../../context/AuthContext'
import { ApiError, getAdminOverview, getPlatformDashboardSummary, getPlatformTrends, type AdminOverview, type PlatformTrendKey, type PlatformTrendStats } from '../../lib/api'
import { formatCurrency, formatDate } from '../../lib/format'
import { attentionLabels } from '../../lib/platformAdmin'
import { businessToday, dashboardRanges, periodFor, periodLabel, rangeGranularity, type DashboardRange } from '../../lib/dashboardPeriod'
import { completeTrendSeries, previousTrendSeries, trendChange, trendTotal } from '../../lib/platformTrends'
import { exportPlatformReportPdf } from '../../lib/reportPdf'
import type { StatInfoKey } from '../../data/statInfo'

const attentionLinks: Record<string, string> = {
  past_due: '?tab=tagihan',
  invoice_stuck: '?tab=tagihan',
  charge_review: '',
  checkout_failed: '',
}

/** Platform figures are counted in UTC. */
const ZONE = 'UTC'

/** Super Admin home: the state of PayLanggan as a business. Laid out like the business summary (DashboardHome), with the same range selector. */
export default function PlatformAdminPage() {
  const { auth } = useAuth()
  const [params, setParams] = useSearchParams()
  const rawRange = params.get('rentang')
  const range: DashboardRange = dashboardRanges.some(item => item.id === rawRange) ? (rawRange as DashboardRange) : 'harian'
  const [overview, setOverview] = useState<AdminOverview | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [trends, setTrends] = useState<PlatformTrendStats | null>(null)
  const [trendsLoading, setTrendsLoading] = useState(true)
  const [trendsError, setTrendsError] = useState<string | null>(null)
  const [exportError, setExportError] = useState<string | null>(null)
  const [exporting, setExporting] = useState(false)
  const [retryBase, setRetryBase] = useState(0)
  const [retryRange, setRetryRange] = useState(0)
  const [clock, setClock] = useState(() => new Date())

  const today = businessToday(ZONE, clock)
  const period = useMemo(() => periodFor(range, today), [range, today])
  const todayLabel = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', year: 'numeric', timeZone: ZONE }).format(clock)

  useEffect(() => {
    const refreshDate = () => setClock(new Date())
    const interval = window.setInterval(refreshDate, 30_000)
    window.addEventListener('focus', refreshDate)
    return () => { window.clearInterval(interval); window.removeEventListener('focus', refreshDate) }
  }, [])

  useEffect(() => {
    if (rawRange && !dashboardRanges.some(item => item.id === rawRange)) {
      const next = new URLSearchParams(params); next.set('rentang', 'harian'); setParams(next, { replace: true })
    }
  }, [rawRange, params, setParams])

  useEffect(() => {
    if (!auth?.token) return
    const controller = new AbortController()
    setLoading(true)
    setError(null)
    getAdminOverview(auth.token, controller.signal)
      .then(setOverview)
      .catch(err => { if (!controller.signal.aborted) setError(err instanceof ApiError ? err.message : 'Gagal memuat ringkasan platform.') })
      .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [auth?.token, retryBase])

  useEffect(() => {
    if (!auth?.token) return
    const controller = new AbortController()
    setTrendsLoading(true); setTrendsError(null); setTrends(null)
    getPlatformTrends(auth.token, { ...period, granularity: rangeGranularity[range] }, controller.signal)
      .then(data => { if (!controller.signal.aborted) setTrends(data) })
      .catch(err => { if (!controller.signal.aborted) setTrendsError(err instanceof ApiError ? err.message : 'Gagal memuat tren pada rentang ini. Coba lagi.') })
      .finally(() => { if (!controller.signal.aborted) setTrendsLoading(false) })
    return () => controller.abort()
  }, [auth?.token, period, range, retryRange])

  async function exportPdf() {
    if (!auth?.token || exporting) return
    setExporting(true)
    setExportError(null)
    try {
      await exportPlatformReportPdf(await getPlatformDashboardSummary(auth.token))
    } catch (err) {
      setExportError(err instanceof Error ? err.message : 'Gagal membuat ekspor. Coba lagi.')
    } finally {
      setExporting(false)
    }
  }

  const count = (value: number | undefined) => value?.toLocaleString('id-ID') ?? '—'
  const money = (value: number | undefined) => value === undefined ? '—' : formatCurrency(value)
  const retryLoad = () => setRetryBase(value => value + 1)
  const retryTrends = () => setRetryRange(value => value + 1)

  const series = useMemo(() => trends ? completeTrendSeries(trends) : [], [trends])
  const previous = useMemo(() => trends?.comparison ? previousTrendSeries(trends) : [], [trends])
  const rangeReady = trends?.from === period.from && trends.to === period.to && trends.granularity === rangeGranularity[range]
  const busy = !trendsError && (trendsLoading || !rangeReady)
  const label = periodLabel(period)
  const bucketLabel = (date: string) => new Intl.DateTimeFormat('id-ID', { day: range === '6b' || range === '12b' ? undefined : 'numeric', month: 'short', year: range === '12b' ? '2-digit' : undefined, timeZone: 'UTC' }).format(new Date(`${date}T12:00:00Z`))
  const points = (key: PlatformTrendKey, withPrevious = false) => series.map((point, index) => ({ date: point.date, value: point[key], label: bucketLabel(point.date), ...(withPrevious && previous[index] ? { previous: previous[index][key], previousLabel: bucketLabel(previous[index].date) } : {}) }))
  const note = (key: PlatformTrendKey) => <ComparisonNote change={trendChange(trends, key)} />
  const chartProps = { timezone: ZONE, caption: label, loading: busy, error: trendsError, onRetry: retryTrends }

  const kpis: Array<{ statistic: StatInfoKey; label: string; value: string; caption: string }> = [
    { statistic: 'platformBusinesses', label: 'Bisnis Terdaftar', value: count(overview?.businesses), caption: `${count(overview?.new_businesses_this_month)} baru bulan ini` },
    { statistic: 'platformSubscriptions', label: 'Langganan Aktif', value: count(overview?.active_subscriptions), caption: `${count(overview?.trialing_subscriptions ?? 0)} masa coba, ${count(overview?.cancelled_subscriptions)} sudah berhenti` },
    { statistic: 'platformMrr', label: 'MRR Platform', value: money(overview?.mrr), caption: 'Langganan aktif yang ditagih lagi bulan depan' },
    { statistic: 'platformRevenueMonth', label: 'Pendapatan Bulan Ini', value: money(overview?.revenue_this_month), caption: 'Tagihan platform yang lunas' },
    { statistic: 'platformPastDue', label: 'Bisnis Menunggak', value: count(overview?.past_due_subscriptions), caption: `Masa tenggang; ${count(overview?.inactive_subscriptions ?? 0)} sudah tidak aktif` },
    { statistic: 'platformOutstanding', label: 'Belum Dibayar', value: money(overview?.outstanding_amount), caption: 'Total tagihan platform menunggu' },
    { statistic: 'platformAutopayFailed', label: 'Debit Otomatis Gagal', value: count(overview?.failed_autopay_this_month), caption: 'Kegagalan bulan ini' },
    { statistic: 'platformSuspended', label: 'Bisnis Ditangguhkan', value: count(overview?.suspended_businesses), caption: 'Tidak bisa masuk dan menagih' },
  ]

  function selectRange(nextRange: DashboardRange) { const next = new URLSearchParams(params); next.set('rentang', nextRange); setParams(next) }

  return <div className="summary-page w-full min-w-0">
    <div className="mb-8 flex flex-wrap items-start justify-between gap-4">
      <DashboardPageHeader title="Ringkasan platform" description="Bisnis yang memakai PayLanggan dan tagihan langganan mereka." />
      <div className="summary-header-actions flex flex-wrap items-center gap-3">
        <span className="summary-date-chip inline-flex h-10 items-center gap-2 rounded-[8px] px-5 text-sm text-body" aria-label={`Tanggal hari ini: ${todayLabel}`}><CalendarDays size={16} aria-hidden="true" /><time dateTime={today}>{todayLabel}</time></span>
        <Link to="/dashboard/platform/bisnis" className={buttonClass('secondary')}>Kelola Bisnis</Link>
        <SubmitButton type="button" onClick={() => void exportPdf()} disabled={loading || exporting || !overview} aria-busy={exporting}><Download size={16} aria-hidden="true" />{exporting ? 'Menyiapkan...' : 'Ekspor'}</SubmitButton>
      </div>
    </div>
    {error && <div role="alert" className="mb-4 flex flex-wrap items-center gap-3 text-sm text-red-600">{error}<SubmitButton type="button" variant="secondary" onClick={retryLoad}>Coba lagi</SubmitButton></div>}
    <ErrorMessage message={exportError} className="mb-4" />
    <p className="mb-3 text-xs font-semibold text-body">Kondisi saat ini</p>
    <section aria-label="Kondisi saat ini" className="summary-kpis summary-platform-kpis grid gap-3">
      {kpis.map(item => <KpiCard key={item.statistic} label={item.label} value={item.value} caption={item.caption} loading={loading} info={<InfoPopover statistic={item.statistic} timezone={ZONE} />} />)}
    </section>
    <div className="my-6 flex flex-wrap items-center justify-between gap-4">
      <Tabs variant="segmented" label="Rentang waktu tren" items={dashboardRanges} value={range} onChange={selectRange} idPrefix="range" controls="platform-charts" />
      <p className="text-sm text-body" aria-live="polite">{label}<span className="mt-1 block text-xs">{ZONE} · {range === 'harian' ? 'Per hari' : range === '3b' ? 'Per minggu' : 'Per bulan'}</span></p>
    </div>
    <div id="platform-charts" role="tabpanel" aria-labelledby={`range-${range}`} aria-busy={busy} className="summary-charts summary-platform-charts grid items-stretch gap-6">
      <SummaryMetricCard {...chartProps} statistic="platformRevenue" total={money(trendTotal(series, 'revenue'))} comparison={note('revenue')}><SummaryChart points={points('revenue', true)} money compare legend="Pendapatan platform" /></SummaryMetricCard>
      <SummaryMetricCard {...chartProps} statistic="platformSignups" total={count(trendTotal(series, 'new_businesses'))} comparison={note('new_businesses')}><SummaryChart points={points('new_businesses')} legend="Bisnis baru" /></SummaryMetricCard>
    </div>

    <GlassPanel className="mt-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-sm font-semibold">Perlu perhatian</h2>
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
      ) : <p className="mt-1 text-xs leading-5 text-body">Tidak ada yang perlu ditindaklanjuti. Semua tagihan dan autopay berjalan normal.</p>}
    </GlassPanel>
  </div>
}
