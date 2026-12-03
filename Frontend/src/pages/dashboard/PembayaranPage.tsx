import { useCallback, useEffect, useRef, useState } from 'react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import Modal from '../../components/ui/Modal'
import Select from '../../components/ui/Select'
import StatusStamp from '../../components/ui/StatusStamp'
import TableSkeleton from '../../components/ui/skeletons/TableSkeleton'
import { useAuth } from '../../context/AuthContext'
import { ApiError, listPayments, type PaymentHistoryItem } from '../../lib/api'
import { formatCurrency } from '../../lib/format'
import { paymentStatusFilters, paymentStatusLabel, providerLabel } from '../../lib/paymentLabels'
import { paymentStamp } from '../../lib/statusStamps'

const PAGE_SIZE = 20

function formatDateTime(value: string | null) {
  return value ? new Date(value).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' }) : '—'
}

function source(item: PaymentHistoryItem) {
  if (item.autopay_charge_id) return 'Debit otomatis'
  if (item.checkout_id) return 'Checkout'
  return 'Pembayaran'
}

/** Payment attempts of all customers, for Admin and Finance. */
export default function PembayaranPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const [items, setItems] = useState<PaymentHistoryItem[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [status, setStatus] = useState('')
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [selected, setSelected] = useState<PaymentHistoryItem | null>(null)
  const latestRequest = useRef(0)

  const load = useCallback(async () => {
    if (!token) return
    const requestID = ++latestRequest.current
    setIsLoading(true)
    setError(null)
    try {
      const result = await listPayments(token, { page, limit: PAGE_SIZE, status: status || undefined })
      if (requestID !== latestRequest.current) return
      setItems(result.items)
      setTotal(result.total)
    } catch (err) {
      if (requestID === latestRequest.current) setError(err instanceof ApiError ? err.message : 'Riwayat pembayaran gagal dimuat.')
    } finally {
      if (requestID === latestRequest.current) setIsLoading(false)
    }
  }, [token, page, status])

  useEffect(() => { void load() }, [load])

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader title="Pembayaran" description="Riwayat transaksi pelanggan dari checkout dan debit otomatis." />

      <div className="mb-4 flex flex-wrap items-center gap-3">
        <div className="w-full sm:w-[220px]">
          <Select label="Filter status pembayaran" hideLabel value={status} onChange={(event) => { setStatus(event.target.value); setPage(1) }}>
            <option value="">Semua status</option>
            {paymentStatusFilters.map((value) => <option key={value} value={value}>{paymentStatusLabel(value)}</option>)}
          </Select>
        </div>
      </div>

      {error && <p role="alert" className="mb-4 text-[13px] text-red-600">{error}</p>}

      {isLoading && items.length === 0 ? (
        <TableSkeleton columns={['Waktu', 'Pelanggan', 'Invoice', 'Metode', 'Jumlah', 'Status', '']} />
      ) : items.length === 0 ? (
        <div className="glass flex min-h-[200px] items-center justify-center rounded-2xl text-center">
          <p className="text-[14px] font-medium text-body">{status ? 'Tidak ada pembayaran dengan status ini.' : 'Belum ada pembayaran.'}</p>
        </div>
      ) : (
        <div className="glass overflow-hidden rounded-2xl" aria-busy={isLoading}>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[880px] text-left text-[13px]">
              <thead className="border-b border-white/40 text-body">
                <tr>{['Waktu', 'Pelanggan', 'Invoice', 'Metode', 'Jumlah', 'Status', ''].map((label) => <th key={label} className={`px-5 py-4 font-semibold ${label === 'Jumlah' ? 'text-right' : ''}`}>{label}</th>)}</tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={item.id} className="border-b border-white/30 last:border-0">
                    <td className="px-5 py-4 text-body">{formatDateTime(item.attempted_at)}</td>
                    <td className="px-5 py-4 font-medium text-ink">{item.customer_name}</td>
                    <td className="px-5 py-4 text-body">{item.invoice_number}</td>
                    <td className="px-5 py-4 text-body">{source(item)} via {providerLabel(item.provider)}</td>
                    <td className="tabular px-5 py-4 text-right font-semibold text-ink">{formatCurrency(item.amount)}</td>
                    <td className="px-5 py-4">
                      <StatusStamp tone={paymentStamp(item.status).tone}>{paymentStamp(item.status).label}</StatusStamp>
                      {item.review_required && <p className="mt-1 text-[12px] text-amber-800">Perlu ditinjau</p>}
                    </td>
                    <td className="px-5 py-4 text-right"><button type="button" onClick={() => setSelected(item)} className="text-[13px] font-semibold text-brand hover:underline">Detail</button></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {totalPages > 1 && (
        <div className="mt-4 flex items-center justify-between text-[13px] text-body">
          <span>Halaman {page} dari {totalPages} ({total} transaksi)</span>
          <div className="flex gap-2">
            <button type="button" onClick={() => setPage((current) => Math.max(1, current - 1))} disabled={page <= 1} className="glass rounded-[8px] px-4 py-1.5 font-medium text-ink disabled:cursor-not-allowed disabled:opacity-50">Sebelumnya</button>
            <button type="button" onClick={() => setPage((current) => Math.min(totalPages, current + 1))} disabled={page >= totalPages} className="glass rounded-[8px] px-4 py-1.5 font-medium text-ink disabled:cursor-not-allowed disabled:opacity-50">Berikutnya</button>
          </div>
        </div>
      )}

      <Modal open={selected !== null} onClose={() => setSelected(null)} title={selected ? `Pembayaran ${selected.invoice_number}` : 'Detail pembayaran'} trapFocus>
        {selected && (
          <>
            <div className="-mt-1 flex items-start justify-between gap-4">
              <div>
                <p className="text-[14px] text-body">{selected.customer_name}</p>
                <p className="tabular mt-1 text-[26px] font-bold text-ink">{formatCurrency(selected.amount)}</p>
              </div>
              <div className="pr-1 pt-2"><StatusStamp tone={paymentStamp(selected.status).tone} size="large">{paymentStamp(selected.status).label}</StatusStamp></div>
            </div>
            <dl className="mt-4">
              {[
                ['Sumber', `${source(selected)} via ${providerLabel(selected.provider)}`],
                ['Dicoba pada', formatDateTime(selected.attempted_at)],
                ['Dibayar pada', formatDateTime(selected.paid_at)],
                ...(selected.session_status ? [['Status di gateway', paymentStatusLabel(selected.session_status)]] : []),
                ...(selected.failure_code ? [['Alasan gagal', selected.failure_code]] : []),
              ].map(([label, value]) => (
                <div key={label} className="doc-line flex justify-between gap-4 border-b py-3 text-[14px] last:border-0">
                  <dt className="text-body">{label}</dt>
                  <dd className="tabular break-all text-right font-medium text-ink">{value}</dd>
                </div>
              ))}
            </dl>
            {selected.review_required && <p className="mt-4 rounded-[8px] border border-current p-3 text-[13px] text-waiting">Status transaksi ini belum pasti. Periksa di dashboard payment gateway sebelum menagih ulang pelanggan.</p>}
          </>
        )}
      </Modal>
    </div>
  )
}
