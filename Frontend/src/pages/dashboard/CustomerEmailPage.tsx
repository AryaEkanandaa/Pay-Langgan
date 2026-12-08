import { useEffect, useState } from 'react'
import { Mail, RefreshCw } from 'lucide-react'
import { useAuth } from '../../context/AuthContext'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import Select from '../../components/ui/Select'
import Modal from '../../components/ui/Modal'
import StatusStamp from '../../components/ui/StatusStamp'
import DataTable, { tableCell, tableRow } from '../../components/ui/DataTable'
import EmptyState from '../../components/ui/EmptyState'
import ErrorMessage, { SuccessMessage } from '../../components/ui/ErrorMessage'
import Pagination from '../../components/ui/Pagination'
import SearchInput from '../../components/ui/SearchInput'
import SubmitButton from '../../components/ui/SubmitButton'
import Switch from '../../components/ui/Switch'
import TextButton from '../../components/ui/TextButton'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import { canLiftSuppression, deliveryErrorLabel } from '../../lib/emailDelivery'
import { formatDate } from '../../lib/format'
import { getCustomerEmailHistory, getCustomerEmailPreview, getEmailReminderPreferences, setEmailReminderPreferences, retryCustomerEmail, liftEmailSuppression, type CustomerEmailLog, type CustomerEmailKind, type CustomerEmailStatus, type CustomerEmailPage as EmailPage, type EmailReminderPreferences } from '../../lib/api'

const kinds: Record<CustomerEmailKind, string> = { invoice_issued: 'Invoice', payment_succeeded: 'Pembayaran berhasil', payment_failed: 'Pembayaran gagal', trial_started: 'Trial dimulai', trial_ending: 'Trial segera berakhir', invoice_due: 'Pengingat jatuh tempo' }
const statuses: Record<CustomerEmailStatus, string> = { queued: 'Dalam antrean', sending: 'Mengirim', sent: 'Terkirim', previewed: 'Preview lokal', failed: 'Gagal', cancelled: 'Dilewati' }
function date(value?: string) { return formatDate(value, true) }

export default function CustomerEmailPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const canWrite = auth?.user.role === 'admin' || auth?.user.role === 'finance'
  const isAdmin = auth?.user.role === 'admin'
  const [page, setPage] = useState(1)
  const [status, setStatus] = useState('')
  const [kind, setKind] = useState('')
  const [search, setSearch] = useState('')
  const [data, setData] = useState<EmailPage | null>(null)
  const [settings, setSettings] = useState<EmailReminderPreferences | null>(null)
  const [revision, setRevision] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [saving, setSaving] = useState(false)
  const [retry, setRetry] = useState<CustomerEmailLog | null>(null)
  const [unblock, setUnblock] = useState<CustomerEmailLog | null>(null)
  const [preview, setPreview] = useState<CustomerEmailLog | null>(null)
  const [previewData, setPreviewData] = useState<{ subject: string; html: string } | null>(null)
  const [previewError, setPreviewError] = useState('')

  useEffect(() => {
    if (!token) return
    const controller = new AbortController()
    void getEmailReminderPreferences(token, controller.signal).then(setSettings).catch((err: unknown) => { if (!controller.signal.aborted) setError(err instanceof Error ? err.message : 'Gagal memuat pengaturan.') })
    return () => controller.abort()
  }, [token])

  useEffect(() => {
    if (!token) return
    const controller = new AbortController()
    setLoading(true)
    let inFlight = false
    const load = async () => {
      if (inFlight || controller.signal.aborted) return
      inFlight = true
      try { const result = await getCustomerEmailHistory(token, page, status, kind, search, controller.signal); if (!controller.signal.aborted) { setData(result); setError('') } }
      catch (err) { if (!controller.signal.aborted) setError(err instanceof Error ? err.message : 'Gagal memuat riwayat email.') }
      finally { inFlight = false; if (!controller.signal.aborted) setLoading(false) }
    }
    const delay = window.setTimeout(() => { void load() }, 250)
    const timer = window.setInterval(() => { if (!document.hidden) void load() }, 5000)
    return () => { controller.abort(); window.clearTimeout(delay); window.clearInterval(timer) }
  }, [token, page, status, kind, search, revision])

  useEffect(() => {
    if (!token || !preview) return
    const controller = new AbortController()
    setPreviewData(null); setPreviewError('')
    void getCustomerEmailPreview(token, preview, controller.signal).then((result) => { if (!controller.signal.aborted) setPreviewData(result) }).catch((err: unknown) => { if (!controller.signal.aborted) setPreviewError(err instanceof Error ? err.message : 'Preview belum tersedia.') })
    return () => controller.abort()
  }, [token, preview])

  async function changeReminders() {
    if (!token || !settings || saving) return
    setSaving(true); setError('')
    try { const result = await setEmailReminderPreferences(token, !settings.enabled); setSettings(result); setNotice(result.enabled ? 'Pengingat otomatis diaktifkan untuk data baru.' : 'Pengingat otomatis dinonaktifkan.') }
    catch (err) { setError(err instanceof Error ? err.message : 'Gagal menyimpan pengaturan.') }
    finally { setSaving(false) }
  }
  async function confirmUnblock() {
    if (!token || !unblock || saving) return
    setSaving(true); setError('')
    try { await liftEmailSuppression(token, unblock); setUnblock(null); setNotice('Alamat diizinkan lagi. Gunakan Coba lagi untuk mengirim ulang email.'); setRevision((v) => v + 1) }
    catch (err) { setError(err instanceof Error ? err.message : 'Gagal mengizinkan alamat.') }
    finally { setSaving(false) }
  }
  async function confirmRetry() {
    if (!token || !retry || saving) return
    setSaving(true); setError('')
    try { await retryCustomerEmail(token, retry); setRetry(null); setNotice('Email masuk antrean kembali.'); setRevision((v) => v + 1) }
    catch (err) { setError(err instanceof Error ? err.message : 'Gagal mencoba ulang email.') }
    finally { setSaving(false) }
  }
  return <div className="space-y-6">
    <DashboardPageHeader title="Email Pelanggan" description="Pantau pengiriman invoice, konfirmasi pembayaran, trial, dan pengingat pelanggan." />
    <section className="glass rounded-2xl p-6" aria-labelledby="reminder-heading">
      <div className="flex flex-wrap items-start justify-between gap-4"><div><h2 id="reminder-heading" className="font-semibold text-ink">Pengingat otomatis</h2><p className="mt-2 text-sm text-body">Trial: 3 hari sebelum berakhir. Invoice: 1 hari sebelum jatuh tempo.</p></div>
        {canWrite ? <Switch label="Pengingat otomatis" checked={settings?.enabled ?? false} disabled={!settings || saving} onChange={() => { void changeReminders() }} /> : <StatusStamp tone={settings?.enabled ? 'paid' : 'muted'}>{settings?.enabled ? 'Aktif' : 'Nonaktif'}</StatusStamp>}
      </div><p className="mt-4 text-sm text-body">Berlaku untuk trial dan invoice yang dibuat sejak pengingat diaktifkan. Pengingat dilewati jika trial berakhir/dibatalkan atau invoice sudah lunas. Invoice yang langsung jatuh tempo saat checkout tidak mendapat pengingat sebelumnya.</p>
      {data && data.mode !== 'smtp' && <p className="mt-3 text-sm text-body">{data.mode === 'preview' ? 'Mode preview: email dibuat sebagai berkas lokal dan belum dikirim ke pelanggan.' : 'Pengiriman email belum aktif pada server.'}</p>}
    </section>
    <SuccessMessage message={notice} />
    <ErrorMessage message={error} />
    <div className="flex flex-wrap items-center gap-3">
      <SearchInput label="Cari pelanggan atau email" placeholder="Cari pelanggan atau email..." value={search} onChange={(e) => { setSearch(e.target.value); setPage(1) }} />
      <div className="w-full sm:w-[200px]"><Select label="Status email" hideLabel value={status} onChange={(e) => { setStatus(e.target.value); setPage(1) }}><option value="">Semua status</option>{Object.entries(statuses).map(([key, value]) => <option key={key} value={key}>{value}</option>)}</Select></div>
      <div className="w-full sm:w-[220px]"><Select label="Jenis email" hideLabel value={kind} onChange={(e) => { setKind(e.target.value); setPage(1) }}><option value="">Semua jenis</option>{Object.entries(kinds).map(([key, value]) => <option key={key} value={key}>{value}</option>)}</Select></div>
      <SubmitButton type="button" variant="secondary" disabled={loading} onClick={() => setRevision((v) => v + 1)} className="sm:ml-auto"><RefreshCw size={16} aria-hidden="true" className={loading ? 'animate-spin' : ''} />Perbarui</SubmitButton>
    </div>
    <div>
      <DataTable
        loading={loading}
        rowCount={data?.items.length ?? 0}
        minWidth={860}
        columns={[{ label: 'Pelanggan' }, { label: 'Jenis email' }, { label: 'Status' }, { label: 'Percobaan' }, { label: 'Dibuat / terkirim' }, { label: 'Aksi', hidden: true }]}
        empty={<EmptyState icon={Mail} title="Belum ada email" description="Email yang masuk antrean akan muncul di sini. Sesuaikan filter jika diperlukan." />}
      >
        {(data?.items ?? []).map((item) => (
          <tr key={`${item.source}-${item.id}`} className={tableRow}>
            <td className={tableCell}><p className="font-semibold text-ink">{item.customer_name}</p><p className="mt-1 break-all text-body">{item.recipient}</p></td>
            <td className={`${tableCell} text-ink`}>{kinds[item.kind]}</td>
            <td className={tableCell}><StatusStamp tone={item.status === 'sent' ? 'paid' : item.status === 'failed' ? 'void' : item.status === 'queued' || item.status === 'sending' ? 'waiting' : 'muted'}>{statuses[item.status]}</StatusStamp>{item.last_error && <p className="mt-2 max-w-56 text-xs text-body">{deliveryErrorLabel(item.last_error)}</p>}</td>
            <td className={`${tableCell} text-body`}>{item.attempts}</td>
            <td className={`${tableCell} text-body`}><p>{date(item.created_at)}</p><p className="mt-1">Terkirim: {date(item.sent_at)}</p></td>
            <td className={tableCell}><div className="flex justify-end gap-3 whitespace-nowrap"><TextButton onClick={() => setPreview(item)} aria-label={`Detail email ${kinds[item.kind]} untuk ${item.customer_name}`}>Detail</TextButton>{isAdmin && canLiftSuppression(item.last_error) && <TextButton write onClick={() => { setError(''); setUnblock(item) }}>Izinkan lagi</TextButton>}{(item.status === 'failed' || canLiftSuppression(item.last_error)) && canWrite && <TextButton write disabled={data?.mode === 'disabled'} onClick={() => { setError(''); setRetry(item) }}>Coba lagi</TextButton>}</div></td>
          </tr>
        ))}
      </DataTable>
      {data && <Pagination page={page} totalPages={Math.max(1, Math.ceil(data.total / 20))} total={data.total} noun="email" disabled={loading} onPage={setPage} />}
    </div>
    <Modal open={Boolean(preview)} onClose={() => setPreview(null)} title="Detail email" size="wide" trapFocus>{preview && <><p className="mb-4 text-sm text-body">{kinds[preview.kind]} · {preview.recipient} · {statuses[preview.status]}</p>{previewError ? <p role="alert" className="text-sm text-body">{previewError}</p> : previewData ? <><h3 className="mb-4 font-semibold text-ink">{previewData.subject}</h3><iframe title="Preview email pelanggan" sandbox="" srcDoc={previewData.html} className="h-[60dvh] w-full rounded-xl border border-border bg-white" /></> : <p className="text-body">Memuat preview…</p>}</>}</Modal>
    <ConfirmDialog open={Boolean(unblock)} onClose={() => setUnblock(null)} onConfirm={() => { void confirmUnblock() }} title="Izinkan email ke alamat ini lagi?" description={`${unblock?.recipient ?? ''} diblokir karena email sebelumnya ditolak server penerima. Izinkan hanya jika alamat sudah diperbaiki atau aktif kembali. Blokir karena laporan spam tidak bisa dibuka dari sini.`} confirmLabel="Izinkan lagi" tone="primary" busy={saving} error={error} />
    <ConfirmDialog open={Boolean(retry)} onClose={() => setRetry(null)} onConfirm={() => { void confirmRetry() }} title="Coba kirim ulang email?" description={`Email akan dimasukkan kembali ke antrean untuk ${retry?.recipient ?? ''}. Pengingat akan diperiksa kembali sebelum dikirim.`} confirmLabel="Masukkan ke antrean" busy={saving} error={error} />
  </div>
}
