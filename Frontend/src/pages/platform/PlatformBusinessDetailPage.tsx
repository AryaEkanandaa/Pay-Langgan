import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { AlertTriangle, ArrowLeft, Ban, CalendarPlus, CreditCard, FileText, PlayCircle, Repeat, Users, Wallet } from 'lucide-react'
import ActivityFeed from '../../components/platform/ActivityFeed'
import AdminTable, { Pager, cell, formatDate, row } from '../../components/platform/AdminTable'
import MarkPaidDialog from '../../components/platform/MarkPaidDialog'
import PlatformInvoiceTable from '../../components/platform/PlatformInvoiceTable'
import StatCard from '../../components/dashboard/StatCard'
import SummaryChart from '../../components/dashboard/SummaryChart'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import GlassPanel from '../../components/ui/GlassPanel'
import Select from '../../components/ui/Select'
import StatusStamp from '../../components/ui/StatusStamp'
import { useAuth } from '../../context/AuthContext'
import { usePagedList } from '../../hooks/usePagedList'
import {
  ApiError,
  extendPlatformSubscription,
  getAdminBusiness,
  listAdminBusinessActivity,
  listAdminBusinessCustomers,
  listAdminBusinessInvoices,
  listAdminBusinessPayments,
  listAdminBusinessPlatformInvoices,
  listAdminBusinessSubscriptions,
  listAdminBusinessUsers,
  reactivateBusiness,
  suspendBusiness,
  type AdminBusinessDetail,
  type AdminPlatformInvoice,
  type AdminTeamMember,
  type DashboardSummary,
  type Invoice,
} from '../../lib/api'
import { activityActor, activityDescription, roleNames } from '../../lib/activityLabels'
import { formatCurrency } from '../../lib/format'
import { businessStanding, monthLabel, platformStatusStamps, suspendReasonError } from '../../lib/platformAdmin'
import { paymentStamp, subscriptionStamp } from '../../lib/statusStamps'

const tabs = [
  { id: 'ringkasan', label: 'Ringkasan' },
  { id: 'tim', label: 'Tim' },
  { id: 'pelanggan', label: 'Pelanggan' },
  { id: 'langganan', label: 'Langganan' },
  { id: 'invoice', label: 'Invoice' },
  { id: 'pembayaran', label: 'Pembayaran' },
  { id: 'tagihan', label: 'Tagihan PayLanggan' },
  { id: 'aktivitas', label: 'Aktivitas' },
] as const
type TabID = (typeof tabs)[number]['id']

function invoiceStamp(invoice: Invoice) {
  if (invoice.status === 'paid') return { tone: 'paid' as const, label: 'Lunas' }
  if (invoice.status === 'cancelled') return { tone: 'muted' as const, label: 'Dibatalkan' }
  if (invoice.status === 'failed') return { tone: 'void' as const, label: 'Gagal' }
  if (invoice.due_date && new Date(invoice.due_date) < new Date()) return { tone: 'void' as const, label: 'Terlambat' }
  return { tone: 'waiting' as const, label: 'Menunggu bayar' }
}

/** One business as the Super Admin sees it: read-only data plus platform actions. */
export default function PlatformBusinessDetailPage() {
  const { id = '' } = useParams()
  const { auth } = useAuth()
  const token = auth?.token ?? ''
  const [params, setParams] = useSearchParams()
  const tab: TabID = tabs.some((item) => item.id === params.get('tab')) ? (params.get('tab') as TabID) : 'ringkasan'
  const [business, setBusiness] = useState<AdminBusinessDetail | null>(null)
  const [summary, setSummary] = useState<DashboardSummary | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notFound, setNotFound] = useState(false)
  const [dialog, setDialog] = useState<'suspend' | 'reactivate' | 'extend' | null>(null)

  const load = useCallback(async () => {
    if (!token) return
    setError(null)
    try {
      const data = await getAdminBusiness(token, id)
      setBusiness(data.business)
      setSummary(data.summary)
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) setNotFound(true)
      else setError(err instanceof ApiError ? err.message : 'Bisnis gagal dimuat.')
    }
  }, [token, id])

  useEffect(() => { void load() }, [load])

  if (notFound) {
    return (
      <div>
        <BackLink />
        <GlassPanel><p className="text-[14px] text-body">Bisnis ini tidak ditemukan atau sudah dihapus.</p></GlassPanel>
      </div>
    )
  }

  const standing = business ? businessStanding(business) : null

  return (
    <div>
      <BackLink />
      <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="font-display text-[24px] font-bold text-ink">{business?.name ?? 'Memuat bisnis...'}</h1>
            {standing && <StatusStamp tone={standing.tone}>{standing.label}</StatusStamp>}
          </div>
          {business && (
            <p className="mt-1 text-[14px] text-body">
              {business.owner_name ? `${business.owner_name} · ${business.owner_email}` : 'Belum ada admin'} · terdaftar {formatDate(business.created_at)}
            </p>
          )}
        </div>
        {business && (
          <div className="flex flex-wrap gap-2">
            {business.platform_status !== 'not_subscribed' && (
              <button type="button" onClick={() => setDialog('extend')} className="doc-line inline-flex h-10 items-center gap-2 rounded-[8px] border px-4 text-[13px] font-semibold text-ink transition-colors hover:bg-canvas dark:hover:bg-white/10">
                <CalendarPlus size={16} /> Perpanjang langganan
              </button>
            )}
            {business.status === 'suspended' ? (
              <button type="button" onClick={() => setDialog('reactivate')} className="inline-flex h-10 items-center gap-2 rounded-[8px] bg-brand px-4 text-[13px] font-semibold text-white hover:opacity-90">
                <PlayCircle size={16} /> Aktifkan kembali
              </button>
            ) : (
              <button type="button" onClick={() => setDialog('suspend')} className="inline-flex h-10 items-center gap-2 rounded-[8px] border border-void/40 px-4 text-[13px] font-semibold text-void transition-colors hover:bg-void/5 dark:text-red-300">
                <Ban size={16} /> Tangguhkan
              </button>
            )}
          </div>
        )}
      </div>

      {error && <p role="alert" className="mb-4 text-[13px] text-red-600">{error}</p>}

      {business?.status === 'suspended' && (
        <div role="status" className="mb-6 flex items-start gap-3 rounded-[12px] border border-void/30 bg-void/5 p-4 text-[14px] text-ink dark:bg-red-500/10">
          <AlertTriangle size={18} className="mt-0.5 shrink-0 text-void dark:text-red-300" />
          <p>
            Ditangguhkan sejak {formatDate(business.suspended_at, true)}. Tim bisnis ini tidak bisa masuk, halaman publiknya ditutup, dan invoice baru tidak diterbitkan.
            {business.suspended_reason && <> Alasan: <span className="font-semibold">{business.suspended_reason}</span></>}
          </p>
        </div>
      )}

      {business && <InfoStrip business={business} />}

      <div role="tablist" aria-label="Data bisnis" className="mb-5 mt-8 flex gap-1 overflow-x-auto overflow-y-hidden border-b border-border">
        {tabs.map((item) => (
          <button
            key={item.id}
            role="tab"
            type="button"
            aria-selected={tab === item.id}
            onClick={() => setParams(item.id === 'ringkasan' ? {} : { tab: item.id }, { replace: true })}
            className={`whitespace-nowrap border-b-2 px-3 py-2.5 text-[13px] font-semibold transition-colors ${tab === item.id ? 'border-brand text-brand dark:text-blue-300' : 'border-transparent text-body hover:text-ink'}`}
          >
            {item.label}
          </button>
        ))}
      </div>

      <div role="tabpanel">
        {tab === 'ringkasan' && <SummaryTab summary={summary} />}
        {tab === 'tim' && <TeamTab token={token} id={id} />}
        {tab === 'pelanggan' && <CustomersTab token={token} id={id} />}
        {tab === 'langganan' && <SubscriptionsTab token={token} id={id} />}
        {tab === 'invoice' && <InvoicesTab token={token} id={id} />}
        {tab === 'pembayaran' && <PaymentsTab token={token} id={id} />}
        {tab === 'tagihan' && <PlatformInvoicesTab token={token} id={id} onChanged={() => void load()} />}
        {tab === 'aktivitas' && <ActivityTab token={token} id={id} />}
      </div>

      {business && (
        <>
          <SuspendDialog token={token} business={business} open={dialog === 'suspend'} onClose={() => setDialog(null)} onDone={(next) => { setBusiness(next); setDialog(null) }} />
          <ReactivateDialog token={token} business={business} open={dialog === 'reactivate'} onClose={() => setDialog(null)} onDone={(next) => { setBusiness(next); setDialog(null) }} />
          <ExtendDialog token={token} business={business} open={dialog === 'extend'} onClose={() => setDialog(null)} onDone={(next) => { setBusiness(next); setDialog(null) }} />
        </>
      )}
    </div>
  )
}

function BackLink() {
  return (
    <Link to="/dashboard/platform/bisnis" className="mb-4 inline-flex items-center gap-1.5 text-[13px] font-semibold text-body hover:text-ink">
      <ArrowLeft size={15} /> Semua bisnis
    </Link>
  )
}

function InfoStrip({ business }: { business: AdminBusinessDetail }) {
  const platform = platformStatusStamps[business.platform_status]
  const items: Array<{ label: string; value: ReactNode; note: string }> = [
    {
      label: 'Langganan PayLanggan',
      value: <StatusStamp tone={platform.tone}>{platform.label}</StatusStamp>,
      note: business.paid_through ? `Aktif sampai ${formatDate(business.paid_through)}${business.auto_renew ? ', diperpanjang otomatis' : ''}` : 'Belum pernah dibayar',
    },
    {
      label: 'Payment gateway',
      value: business.gateway_provider ? `${business.gateway_provider === 'xendit' ? 'Xendit' : business.gateway_provider}${business.gateway_environment === 'sandbox' ? ' (sandbox)' : ''}` : 'Belum diatur',
      note: business.gateway_verified_at ? `Terverifikasi ${formatDate(business.gateway_verified_at)}` : 'Belum terverifikasi',
    },
    { label: 'Anggota tim aktif', value: business.users.toLocaleString('id-ID'), note: `Zona waktu ${business.timezone}` },
    { label: 'Integrasi website', value: `${business.embed_sites} situs`, note: 'Situs embed yang aktif' },
  ]
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      {items.map((item) => (
        <GlassPanel key={item.label} className="!p-5">
          <p className="text-[12px] font-medium text-body">{item.label}</p>
          <div className="mt-2 text-[16px] font-semibold text-ink">{item.value}</div>
          <p className="mt-1.5 text-[12px] text-body">{item.note}</p>
        </GlassPanel>
      ))}
    </div>
  )
}

function SummaryTab({ summary }: { summary: DashboardSummary | null }) {
  const loading = summary === null
  const points = (summary?.monthly_performance ?? []).map((point) => ({ date: point.month, value: point.value, label: monthLabel(point.month) }))
  return (
    <div className="space-y-5">
      <div className="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
        <StatCard icon={Users} label="Pelanggan aktif" caption="Pelanggan dengan langganan berjalan" value={summary?.active_customers.toLocaleString('id-ID')} isLoading={loading} />
        <StatCard icon={Repeat} label="Langganan aktif" caption={`${summary?.new_subscriptions ?? 0} baru, ${summary?.cancelled_subscriptions ?? 0} berhenti bulan ini`} value={summary?.active_subscriptions.toLocaleString('id-ID')} isLoading={loading} />
        <StatCard icon={Wallet} label="MRR" caption="Pendapatan berulang bulanan" value={summary ? formatCurrency(summary.mrr) : undefined} isLoading={loading} />
        <StatCard icon={CreditCard} label="Pendapatan bulan ini" caption={`${summary?.payments_succeeded ?? 0} pembayaran berhasil`} value={summary ? formatCurrency(summary.revenue_this_month) : undefined} isLoading={loading} />
        <StatCard icon={FileText} label="Belum dibayar" caption={`${summary?.due_invoices ?? 0} invoice menunggu`} value={summary ? formatCurrency(summary.outstanding_amount) : undefined} isLoading={loading} />
        <StatCard icon={AlertTriangle} label="Terlambat" caption="Invoice lewat jatuh tempo" value={summary ? formatCurrency(summary.overdue_amount) : undefined} isLoading={loading} />
      </div>
      {points.length > 0 && (
        <GlassPanel>
          <h2 className="mb-2 text-[15px] font-semibold text-ink">Pendapatan per bulan</h2>
          <SummaryChart points={points} money legend="Pendapatan bisnis per bulan" />
        </GlassPanel>
      )}
    </div>
  )
}

function TeamTab({ token, id }: { token: string; id: string }) {
  const [members, setMembers] = useState<AdminTeamMember[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => {
    const controller = new AbortController()
    listAdminBusinessUsers(token, id, controller.signal)
      .then(setMembers)
      .catch((err) => { if (!controller.signal.aborted) setError(err instanceof ApiError ? err.message : 'Tim gagal dimuat.') })
    return () => controller.abort()
  }, [token, id])
  return (
    <>
      {error && <p role="alert" className="mb-4 text-[13px] text-red-600">{error}</p>}
      <AdminTable loading={members === null} rowCount={members?.length ?? 0} empty="Bisnis ini belum punya anggota tim." columns={[{ label: 'Nama' }, { label: 'Email' }, { label: 'Peran' }, { label: 'Bergabung' }, { label: 'Status' }]}>
        {(members ?? []).map((member) => (
          <tr key={member.id} className={row}>
            <td className={`${cell} font-medium text-ink`}>{member.name}</td>
            <td className={`${cell} text-body`}>{member.email}</td>
            <td className={`${cell} text-body`}>{roleNames[member.role] ?? member.role}</td>
            <td className={`${cell} text-body`}>{formatDate(member.created_at)}</td>
            <td className={cell}>{member.deactivated_at ? <StatusStamp tone="muted">Akses dicabut</StatusStamp> : <StatusStamp tone="paid">Aktif</StatusStamp>}</td>
          </tr>
        ))}
      </AdminTable>
    </>
  )
}

function ListError({ error }: { error: string | null }) {
  return error ? <p role="alert" className="mb-4 text-[13px] text-red-600">{error}</p> : null
}

function CustomersTab({ token, id }: { token: string; id: string }) {
  const list = usePagedList((page, signal) => listAdminBusinessCustomers(token, id, { page }, signal), [token, id], 'Pelanggan gagal dimuat.')
  return (
    <>
      <ListError error={list.error} />
      <AdminTable loading={list.loading} rowCount={list.items.length} empty="Belum ada pelanggan." columns={[{ label: 'Nama' }, { label: 'Email' }, { label: 'Kontak' }, { label: 'Ditambahkan' }]}>
        {list.items.map((customer) => (
          <tr key={customer.id} className={row}>
            <td className={`${cell} font-medium text-ink`}>{customer.name}</td>
            <td className={`${cell} text-body`}>{customer.email ?? '—'}</td>
            <td className={`${cell} text-body`}>{customer.contact ?? '—'}</td>
            <td className={`${cell} text-body`}>{formatDate(customer.created_at)}</td>
          </tr>
        ))}
      </AdminTable>
      <Pager page={list.page} totalPages={list.totalPages} total={list.total} noun="pelanggan" onPage={list.setPage} />
    </>
  )
}

function SubscriptionsTab({ token, id }: { token: string; id: string }) {
  const [status, setStatus] = useState('')
  const list = usePagedList((page, signal) => listAdminBusinessSubscriptions(token, id, { page, status }, signal), [token, id, status], 'Langganan gagal dimuat.')
  return (
    <>
      <div className="mb-4 w-full sm:w-[200px]">
        <Select label="Status langganan" hideLabel value={status} onChange={(event) => setStatus(event.target.value)}>
          <option value="">Semua status</option>
          {Object.entries(subscriptionStamp).map(([value, stamp]) => <option key={value} value={value}>{stamp.label}</option>)}
        </Select>
      </div>
      <ListError error={list.error} />
      <AdminTable loading={list.loading} rowCount={list.items.length} empty="Tidak ada langganan." columns={[{ label: 'Pelanggan' }, { label: 'Plan' }, { label: 'Status' }, { label: 'Mulai' }, { label: 'Tagihan berikutnya' }, { label: 'Harga', align: 'right' }]}>
        {list.items.map((subscription) => {
          const stamp = subscriptionStamp[subscription.status] ?? { tone: 'muted' as const, label: subscription.status }
          return (
            <tr key={subscription.id} className={row}>
              <td className={`${cell} font-medium text-ink`}>{subscription.customer_name ?? '—'}</td>
              <td className={`${cell} text-body`}>{subscription.plan_name || '—'}</td>
              <td className={cell}><StatusStamp tone={stamp.tone}>{stamp.label}</StatusStamp></td>
              <td className={`${cell} text-body`}>{formatDate(subscription.start_date)}</td>
              <td className={`${cell} text-body`}>{formatDate(subscription.next_billing_date)}</td>
              <td className={`${cell} tabular text-right text-ink`}>{subscription.plan_price !== undefined ? formatCurrency(subscription.plan_price) : '—'}</td>
            </tr>
          )
        })}
      </AdminTable>
      <Pager page={list.page} totalPages={list.totalPages} total={list.total} noun="langganan" onPage={list.setPage} />
    </>
  )
}

function InvoicesTab({ token, id }: { token: string; id: string }) {
  const [status, setStatus] = useState('')
  const list = usePagedList((page, signal) => listAdminBusinessInvoices(token, id, { page, status }, signal), [token, id, status], 'Invoice gagal dimuat.')
  return (
    <>
      <div className="mb-4 w-full sm:w-[200px]">
        <Select label="Status invoice" hideLabel value={status} onChange={(event) => setStatus(event.target.value)}>
          <option value="">Semua status</option>
          <option value="pending">Menunggu bayar</option>
          <option value="paid">Lunas</option>
          <option value="cancelled">Dibatalkan</option>
        </Select>
      </div>
      <ListError error={list.error} />
      <AdminTable loading={list.loading} rowCount={list.items.length} empty="Tidak ada invoice." columns={[{ label: 'Nomor' }, { label: 'Pelanggan' }, { label: 'Plan' }, { label: 'Jatuh tempo' }, { label: 'Status' }, { label: 'Jumlah', align: 'right' }]}>
        {list.items.map((invoice) => {
          const stamp = invoiceStamp(invoice)
          return (
            <tr key={invoice.id} className={row}>
              <td className={`${cell} tabular font-medium text-ink`}>{invoice.invoice_number}</td>
              <td className={`${cell} text-body`}>{invoice.customer_name}</td>
              <td className={`${cell} text-body`}>{invoice.plan_name || '—'}</td>
              <td className={`${cell} text-body`}>{formatDate(invoice.due_date)}</td>
              <td className={cell}><StatusStamp tone={stamp.tone}>{stamp.label}</StatusStamp></td>
              <td className={`${cell} tabular text-right font-semibold text-ink`}>{formatCurrency(invoice.amount)}</td>
            </tr>
          )
        })}
      </AdminTable>
      <Pager page={list.page} totalPages={list.totalPages} total={list.total} noun="invoice" onPage={list.setPage} />
    </>
  )
}

function PaymentsTab({ token, id }: { token: string; id: string }) {
  const list = usePagedList((page, signal) => listAdminBusinessPayments(token, id, { page }, signal), [token, id], 'Pembayaran gagal dimuat.')
  return (
    <>
      <ListError error={list.error} />
      <AdminTable loading={list.loading} rowCount={list.items.length} empty="Belum ada pembayaran." columns={[{ label: 'Waktu' }, { label: 'Pelanggan' }, { label: 'Invoice' }, { label: 'Metode' }, { label: 'Status' }, { label: 'Jumlah', align: 'right' }]}>
        {list.items.map((payment) => {
          const stamp = paymentStamp(payment.status)
          return (
            <tr key={payment.id} className={row}>
              <td className={`${cell} text-body`}>{formatDate(payment.paid_at ?? payment.created_at, true)}</td>
              <td className={`${cell} font-medium text-ink`}>{payment.customer_name}</td>
              <td className={`${cell} tabular text-body`}>{payment.invoice_number}</td>
              <td className={`${cell} text-body`}>{payment.provider === 'manual' ? 'Manual' : payment.provider === 'xendit' ? 'Xendit' : payment.provider}</td>
              <td className={cell}><StatusStamp tone={stamp.tone}>{stamp.label}</StatusStamp></td>
              <td className={`${cell} tabular text-right font-semibold text-ink`}>{formatCurrency(payment.amount)}</td>
            </tr>
          )
        })}
      </AdminTable>
      <Pager page={list.page} totalPages={list.totalPages} total={list.total} noun="pembayaran" onPage={list.setPage} />
    </>
  )
}

function PlatformInvoicesTab({ token, id, onChanged }: { token: string; id: string; onChanged: () => void }) {
  const list = usePagedList((page, signal) => listAdminBusinessPlatformInvoices(token, id, { page }, signal), [token, id], 'Tagihan PayLanggan gagal dimuat.')
  const [paying, setPaying] = useState<AdminPlatformInvoice | null>(null)
  return (
    <>
      <ListError error={list.error} />
      <PlatformInvoiceTable invoices={list.items} loading={list.loading} onMarkPaid={setPaying} showBusiness={false} />
      <Pager page={list.page} totalPages={list.totalPages} total={list.total} noun="tagihan" onPage={list.setPage} />
      <MarkPaidDialog token={token} invoice={paying} onClose={() => setPaying(null)} onDone={() => { setPaying(null); list.reload(); onChanged() }} />
    </>
  )
}

function ActivityTab({ token, id }: { token: string; id: string }) {
  const list = usePagedList((page, signal) => listAdminBusinessActivity(token, id, { page }, signal), [token, id], 'Aktivitas gagal dimuat.')
  return (
    <>
      <ListError error={list.error} />
      <ActivityFeed
        loading={list.loading}
        empty="Belum ada aktivitas tim di bisnis ini."
        items={list.items.map((entry) => ({ id: entry.id, createdAt: entry.created_at, actor: activityActor(entry), description: activityDescription(entry) }))}
      />
      <Pager page={list.page} totalPages={list.totalPages} total={list.total} noun="aktivitas" onPage={list.setPage} />
    </>
  )
}

interface ActionDialogProps {
  token: string
  business: AdminBusinessDetail
  open: boolean
  onClose: () => void
  onDone: (business: AdminBusinessDetail) => void
}

function useAction(open: boolean) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => { if (open) setError(null) }, [open])
  async function run(action: () => Promise<void>, fallback: string) {
    setBusy(true)
    setError(null)
    try {
      await action()
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : fallback)
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, run }
}

function SuspendDialog({ token, business, open, onClose, onDone }: ActionDialogProps) {
  const [reason, setReason] = useState('')
  const [touched, setTouched] = useState(false)
  const action = useAction(open)
  useEffect(() => { if (open) { setReason(''); setTouched(false) } }, [open])
  const reasonError = suspendReasonError(reason)
  return (
    <ConfirmDialog
      open={open}
      onClose={onClose}
      onConfirm={() => { setTouched(true); if (!reasonError) void action.run(async () => onDone(await suspendBusiness(token, business.id, reason.trim())), 'Bisnis belum dapat ditangguhkan.') }}
      title={`Tangguhkan ${business.name}?`}
      confirmLabel="Tangguhkan bisnis"
      busy={action.busy}
      error={action.error}
      description="Semua anggota tim langsung keluar dan tidak bisa masuk lagi. Portal pelanggan, checkout embed, dan API integrasinya ditutup, dan invoice baru tidak diterbitkan sampai bisnis diaktifkan kembali. Data tidak dihapus."
    >
      <label className="mt-4 block text-[13px] font-medium text-body">
        Alasan penangguhan
        <textarea
          value={reason}
          onChange={(event) => setReason(event.target.value)}
          onBlur={() => setTouched(true)}
          maxLength={500}
          rows={3}
          aria-invalid={touched && reasonError !== null}
          placeholder="Contoh: tagihan PayLanggan belum dibayar 2 bulan"
          className="doc-field mt-1.5 block w-full rounded-[8px] border px-3 py-2 text-[14px] text-ink placeholder:text-muted"
        />
      </label>
      {touched && reasonError && <p className="mt-1.5 text-[12px] text-void dark:text-red-300">{reasonError}</p>}
    </ConfirmDialog>
  )
}

function ReactivateDialog({ token, business, open, onClose, onDone }: ActionDialogProps) {
  const action = useAction(open)
  return (
    <ConfirmDialog
      open={open}
      onClose={onClose}
      onConfirm={() => void action.run(async () => onDone(await reactivateBusiness(token, business.id)), 'Bisnis belum dapat diaktifkan kembali.')}
      tone="primary"
      title={`Aktifkan kembali ${business.name}?`}
      confirmLabel="Aktifkan kembali"
      busy={action.busy}
      error={action.error}
      description="Tim bisnis ini bisa masuk lagi dan halaman publiknya dibuka. Invoice periode yang terlewat selama penangguhan akan diterbitkan oleh proses penagihan berikutnya."
    />
  )
}

function ExtendDialog({ token, business, open, onClose, onDone }: ActionDialogProps) {
  const [months, setMonths] = useState('1')
  const [note, setNote] = useState('')
  const action = useAction(open)
  useEffect(() => { if (open) { setMonths('1'); setNote('') } }, [open])
  const from = business.paid_through && new Date(business.paid_through) > new Date() ? `akhir periode sekarang (${formatDate(business.paid_through)})` : 'hari ini'
  return (
    <ConfirmDialog
      open={open}
      onClose={onClose}
      onConfirm={() => void action.run(async () => onDone(await extendPlatformSubscription(token, business.id, Number(months), note.trim())), 'Langganan belum dapat diperpanjang.')}
      tone="primary"
      title="Perpanjang langganan PayLanggan"
      confirmLabel="Perpanjang gratis"
      busy={action.busy}
      error={action.error}
      description={<>Tambahkan masa aktif gratis untuk <strong>{business.name}</strong>, dihitung dari {from}. Tidak ada tagihan yang dibuat.</>}
    >
      <div className="mt-4 grid gap-3">
        <Select label="Lama perpanjangan" value={months} onChange={(event) => setMonths(event.target.value)}>
          {Array.from({ length: 12 }, (_, index) => <option key={index + 1} value={String(index + 1)}>{index + 1} bulan</option>)}
        </Select>
        <label className="block text-[13px] font-medium text-body">
          Catatan (opsional)
          <textarea value={note} onChange={(event) => setNote(event.target.value)} maxLength={500} rows={2} placeholder="Contoh: kompensasi gangguan layanan" className="doc-field mt-1.5 block w-full rounded-[8px] border px-3 py-2 text-[14px] text-ink placeholder:text-muted" />
        </label>
      </div>
    </ConfirmDialog>
  )
}
