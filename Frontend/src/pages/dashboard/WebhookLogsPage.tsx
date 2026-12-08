import { useContext, useEffect, useState } from 'react'
import { Copy, Eye, RefreshCw, Webhook } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import Modal from '../../components/ui/Modal'
import Select from '../../components/ui/Select'
import DataTable, { tableCell, tableRow } from '../../components/ui/DataTable'
import EmptyState from '../../components/ui/EmptyState'
import ErrorMessage from '../../components/ui/ErrorMessage'
import Pagination from '../../components/ui/Pagination'
import StatusStamp, { type StampTone } from '../../components/ui/StatusStamp'
import SubmitButton from '../../components/ui/SubmitButton'
import TextButton from '../../components/ui/TextButton'
import { useAuth } from '../../context/AuthContext'
import { getNewWebhookCount, getWebhookLogs, type WebhookLogDTO, type WebhookLogPageDTO } from '../../lib/api'
import { NavNotificationsContext } from '../../hooks/useNavNotifications'

const columns = [{ label: 'Waktu diterima' }, { label: 'Gateway / event' }, { label: 'Referensi' }, { label: 'Status' }, { label: 'HTTP' }, { label: 'Aksi', hidden: true }]
const statusConfig: Record<WebhookLogDTO['status'], { label: string; tone: StampTone }> = {
  accepted: { label: 'Diterima', tone: 'paid' },
  duplicate: { label: 'Duplikat', tone: 'waiting' },
  failed: { label: 'Gagal', tone: 'void' },
}
const errors: Record<string, string> = {
  authentication_failed: 'Verifikasi webhook gagal. Periksa token Xendit atau konfigurasi akun Midtrans.',
  invalid_event: 'Event tidak valid atau tidak cocok dengan transaksi bisnis ini.',
  state_conflict: 'Status transaksi tidak mengizinkan event ini diproses.',
  not_found: 'Konfigurasi atau transaksi tidak ditemukan.',
  processing_failed: 'Terjadi kesalahan saat memproses event. Periksa log backend.',
}
const date = (value: string) => new Date(value).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'medium' })

function WebhookStamp({ status }: { status: WebhookLogDTO['status'] }) {
  const config = statusConfig[status]
  return <StatusStamp tone={config.tone}>{config.label}</StatusStamp>
}

export default function WebhookLogsPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const notifications = useContext(NavNotificationsContext)
  const markSeen = notifications?.markWebhooksSeen
  const [visitBaseline, setVisitBaseline] = useState<string | null>(null)
  const [loadedThrough, setLoadedThrough] = useState<string | null>(null)
  const [data, setData] = useState<WebhookLogPageDTO | null>(null)
  const [page, setPage] = useState(1)
  const [provider, setProvider] = useState('')
  const [status, setStatus] = useState('')
  const [reload, setReload] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [selected, setSelected] = useState<WebhookLogDTO | null>(null)
  const [copied, setCopied] = useState(false)
  const [copyError, setCopyError] = useState(false)

  useEffect(() => {
    if (!token) return
    const controller = new AbortController()
    setLoading(true)
    setError(null)
    async function load() {
      // Capture server time before the list request. Later arrivals remain unread.
      const unread = await getNewWebhookCount(token!, controller.signal).catch(() => null)
      const result = await getWebhookLogs(token!, page, provider, status, controller.signal)
      if (controller.signal.aborted) return
      if (unread) {
        setVisitBaseline(previous => previous ?? unread.last_seen_at)
        setLoadedThrough(unread.checked_at)
      }
      setData(result)
    }
    void load()
      .catch(() => { if (!controller.signal.aborted) setError('Log webhook belum dapat dimuat. Silakan coba lagi.') })
      .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [token, page, provider, status, reload])

  // Run after the list is rendered, preserving the old visit baseline in memory.
  useEffect(() => {
    if (loading || error || !data || !loadedThrough || !markSeen) return
    const controller = new AbortController()
    void markSeen(loadedThrough, controller.signal).catch(() => { /* Retry on refresh; keep the last known badge. */ })
    return () => controller.abort()
  }, [loading, error, data, loadedThrough, markSeen])

  async function copyDetail() {
    try {
      await navigator.clipboard.writeText(JSON.stringify(selected, null, 2))
      setCopied(true)
      setCopyError(false)
    } catch {
      setCopyError(true)
    }
  }

  const totalPages = Math.max(1, Math.ceil((data?.total ?? 0) / (data?.limit ?? 20)))

  return (
    <div>
      <DashboardPageHeader title="Webhook Logs" description="Pantau notifikasi pembayaran dari Xendit dan Midtrans ke PayLanggan." />
      <div className="mb-4 flex flex-wrap items-center gap-3">
        <div className="w-full sm:w-[220px]">
        <Select label="Gateway" hideLabel value={provider} onChange={event => { setProvider(event.target.value); setPage(1) }}>
          <option value="">Semua gateway</option>
          <option value="xendit">Xendit</option>
          <option value="midtrans">Midtrans</option>
        </Select>
        </div>
        <div className="w-full sm:w-[220px]">
        <Select label="Status webhook" hideLabel value={status} onChange={event => { setStatus(event.target.value); setPage(1) }}>
          <option value="">Semua status</option>
          <option value="accepted">Diterima</option>
          <option value="duplicate">Duplikat</option>
          <option value="failed">Gagal</option>
        </Select>
        </div>
        <SubmitButton type="button" variant="secondary" disabled={loading} onClick={() => setReload(value => value + 1)} className="gap-2 sm:ml-auto">
          <RefreshCw size={16} className={loading ? 'animate-spin' : ''} />Perbarui
        </SubmitButton>
      </div>
      <p className="mb-4 text-[12px] text-muted">Status di sini menunjukkan penerimaan webhook, bukan status pembayaran.</p>
      {(notifications?.counts.webhooks ?? 0) > 0 && !loading && <button type="button" className="webhook-new-notice mb-4 rounded-[8px] px-4 py-2 text-sm font-semibold focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand" onClick={() => { setPage(1); setReload(value => value + 1) }} aria-live="polite">{notifications?.counts.webhooks} log baru, muat ulang</button>}
      <ErrorMessage message={error} className="mb-4" />
      {!error && (
        <DataTable
          loading={loading}
          rowCount={data?.items.length ?? 0}
          minWidth={900}
          columns={columns}
          empty={<EmptyState icon={Webhook} title={`Belum ada webhook${provider || status ? ' yang sesuai filter' : ''}`} description="Notifikasi yang mencapai endpoint PayLanggan akan muncul di sini." />}
        >
          {(data?.items ?? []).map(log => {
            const isNew = visitBaseline !== null && new Date(log.received_at).getTime() > new Date(visitBaseline).getTime()
            return (
              <tr key={log.id} className={`${tableRow} ${isNew ? 'webhook-row-new' : ''}`}>
                <td className={`${tableCell} whitespace-nowrap text-body`}>{date(log.received_at)}{isNew && <span className="webhook-new-label ml-2 inline-flex items-center gap-1.5 rounded-[8px] px-2 py-0.5 text-[11px] font-semibold"><span aria-hidden="true" className="size-1.5 rounded-full bg-current" />Baru</span>}</td>
                <td className={tableCell}>
                  <p className="font-medium capitalize text-ink">{log.provider}</p>
                  <p className="mt-1 text-[12px] text-muted">{log.event_type || 'Event tidak terbaca'}</p>
                </td>
                <td className={`${tableCell} max-w-56`}><p className="truncate font-mono text-[12px] text-body" title={log.reference_id}>{log.reference_id || '—'}</p></td>
                <td className={tableCell}>
                  <WebhookStamp status={log.status} />
                  {log.status !== 'failed' && <p className="mt-1 text-[12px] text-muted">{log.processed ? 'Sudah diproses' : 'Belum tercatat diproses'}</p>}
                </td>
                <td className={`${tableCell} font-medium text-ink`}>{log.http_status}</td>
                <td className={`${tableCell} text-right`}>
                  <TextButton className="inline-flex items-center gap-1.5" onClick={() => { setSelected(log); setCopied(false); setCopyError(false) }}>
                    <Eye size={15} aria-hidden="true" />Detail
                  </TextButton>
                </td>
              </tr>
            )
          })}
        </DataTable>
      )}
      {data && !error && <Pagination page={page} totalPages={totalPages} total={data.total} noun="log" disabled={loading} onPage={setPage} />}
      <p className="mt-4 text-[12px] text-muted">Webhook yang gagal mencapai server hanya dapat diperiksa melalui riwayat pengiriman pada dashboard gateway.</p>
      <Modal open={selected !== null} onClose={() => setSelected(null)} title="Detail webhook">
        {selected && (
          <div className="space-y-5">
            <div className="flex items-center justify-between gap-3">
              <p className="text-[13px] font-semibold capitalize text-ink">{selected.provider}</p>
              <WebhookStamp status={selected.status} />
            </div>
            <dl className="space-y-4 rounded-xl bg-paper p-4 text-[13px]">
              {[
                ['Waktu diterima', date(selected.received_at)],
                ['Event', selected.event_type || '—'],
                ['Referensi transaksi', selected.reference_id || '—'],
                ['Respons HTTP', String(selected.http_status)],
                ['Waktu pemrosesan', `${selected.duration_ms} ms`],
              ].map(([label, value]) => (
                <div key={label}><dt className="text-muted">{label}</dt><dd className="mt-1 break-all font-medium text-ink">{value}</dd></div>
              ))}
            </dl>
            {selected.error_code && <p className="rounded-xl bg-red-100 p-4 text-[13px] text-red-700">{errors[selected.error_code] ?? 'Pemrosesan webhook gagal.'}</p>}
            <ErrorMessage message={copyError ? 'Browser tidak mengizinkan penyalinan otomatis.' : null} />
            <SubmitButton type="button" variant="secondary" onClick={copyDetail} className="w-full gap-2"><Copy size={16} />{copied ? 'Tersalin' : 'Salin detail'}</SubmitButton>
          </div>
        )}
      </Modal>
    </div>
  )
}
