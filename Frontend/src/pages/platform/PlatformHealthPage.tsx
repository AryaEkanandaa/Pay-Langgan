import { useEffect, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { CreditCard, Mail, Plug, Receipt, Webhook } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import StatCard from '../../components/dashboard/StatCard'
import { formatDate } from '../../components/platform/AdminTable'
import GlassPanel from '../../components/ui/GlassPanel'
import Skeleton from '../../components/ui/Skeleton'
import { useAuth } from '../../context/AuthContext'
import { ApiError, getAdminHealth, type AdminBusinessCount, type AdminHealth } from '../../lib/api'
import { formatCurrency } from '../../lib/format'
import { periodLabel } from '../../lib/platformAdmin'

/** Where the system needs an operator: failed webhooks and emails, missing setup, stuck billing. */
export default function PlatformHealthPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const [health, setHealth] = useState<AdminHealth | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!token) return
    const controller = new AbortController()
    getAdminHealth(token, controller.signal)
      .then(setHealth)
      .catch((err) => { if (!controller.signal.aborted) setError(err instanceof ApiError ? err.message : 'Kesehatan sistem gagal dimuat.') })
    return () => controller.abort()
  }, [token])

  const loading = health === null && !error
  return (
    <div className="space-y-6">
      <DashboardPageHeader title="Kesehatan sistem" description="Masalah yang perlu dicek di semua bisnis, 7 hari terakhir." className="mb-0" />
      {error && <p role="alert" className="text-[13px] text-red-600">{error}</p>}

      <div className="grid gap-5 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard icon={Webhook} label="Webhook gagal" caption="Dari payment gateway bisnis" value={health?.webhook_failures_7d.toLocaleString('id-ID')} isLoading={loading} />
        <StatCard icon={Mail} label="Email gagal terkirim" caption="Invoice, kuitansi, dan pengingat" value={health?.email_failures_7d.toLocaleString('id-ID')} isLoading={loading} />
        <StatCard icon={CreditCard} label="Autopay perlu ditinjau" caption="Status dari Xendit belum pasti" value={health?.review_charges.toLocaleString('id-ID')} isLoading={loading} />
        <StatCard icon={Receipt} label="Checkout macet" caption="Dibuat lebih dari 15 menit lalu" value={health?.stuck_checkouts.toLocaleString('id-ID')} isLoading={loading} />
      </div>

      <div className="grid gap-5 xl:grid-cols-2">
        <CountList title="Webhook gagal per bisnis" empty="Tidak ada webhook gagal." loading={loading} items={health?.webhook_failures} unit="gagal" />
        <CountList title="Email gagal per bisnis" empty="Tidak ada email gagal." loading={loading} items={health?.email_failures} unit="gagal" />
        <CountList title="Bisnis aktif tanpa payment gateway" empty="Semua bisnis aktif sudah mengatur payment gateway." loading={loading} items={health?.without_gateway} unit="pelanggan" icon={<Plug size={15} />} />
        <Panel title="Tagihan tertahan" hint="Belum lunas padahal periodenya sudah lewat. Bisnis tidak bisa checkout ulang sendiri; tandai lunas jika sudah dibayar di luar Xendit, atau perpanjang langganannya.">
          {loading ? <Rows /> : health && health.stuck_invoices.length > 0 ? (
            <ul>
              {health.stuck_invoices.map((invoice) => (
                <li key={invoice.id} className="doc-line flex items-center justify-between gap-4 border-b py-3 last:border-0">
                  <div className="min-w-0">
                    <Link to={`/dashboard/platform/bisnis/${invoice.business_id}?tab=tagihan`} className="font-semibold text-ink hover:text-brand hover:underline">{invoice.business_name}</Link>
                    <p className="text-[12px] text-body">{periodLabel(invoice.period_start, invoice.period_end)}</p>
                  </div>
                  <span className="tabular text-[13px] font-semibold text-ink">{formatCurrency(invoice.amount)}</span>
                </li>
              ))}
            </ul>
          ) : <p className="py-3 text-[13px] text-body">Tidak ada tagihan tertahan.</p>}
        </Panel>
      </div>
    </div>
  )
}

function Panel({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  return (
    <GlassPanel>
      <h2 className="text-[15px] font-semibold text-ink">{title}</h2>
      {hint && <p className="mt-1 text-[12px] text-body">{hint}</p>}
      <div className="mt-2">{children}</div>
    </GlassPanel>
  )
}

function Rows() {
  return <div className="space-y-3 py-2">{Array.from({ length: 3 }, (_, index) => <Skeleton key={index} className="h-4 w-full" />)}</div>
}

function CountList({ title, empty, loading, items, unit, icon }: { title: string; empty: string; loading: boolean; items?: AdminBusinessCount[]; unit: string; icon?: ReactNode }) {
  return (
    <Panel title={title}>
      {loading ? <Rows /> : items && items.length > 0 ? (
        <ul>
          {items.map((item) => (
            <li key={item.business_id} className="doc-line flex items-center justify-between gap-4 border-b py-3 last:border-0">
              <div className="flex min-w-0 items-center gap-2">
                {icon && <span className="text-body">{icon}</span>}
                <Link to={`/dashboard/platform/bisnis/${item.business_id}`} className="truncate font-semibold text-ink hover:text-brand hover:underline">{item.business_name}</Link>
              </div>
              <span className="shrink-0 text-[13px] text-body">
                <span className="tabular font-semibold text-ink">{item.count.toLocaleString('id-ID')}</span> {unit}
                {item.last_at && <> · terakhir {formatDate(item.last_at, true)}</>}
              </span>
            </li>
          ))}
        </ul>
      ) : <p className="py-3 text-[13px] text-body">{empty}</p>}
    </Panel>
  )
}
