import { useAuth } from '../../context/AuthContext'
import { getPlatformInvoiceDocument, type PlatformInvoice } from '../../lib/api'
import { formatCurrency } from '../../lib/format'
import { platformInvoiceNumber } from '../../lib/platformInvoice'
import EmptyState from '../ui/EmptyState'
import ErrorMessage from '../ui/ErrorMessage'
import GlassPanel from '../ui/GlassPanel'
import StatusStamp from '../ui/StatusStamp'
import TextButton from '../ui/TextButton'
import { billingDate } from './format'
import { usePlatformInvoicePrint } from './usePlatformInvoicePrint'

interface InvoiceHistoryProps {
  invoices: PlatformInvoice[]
  resumableInvoiceId?: string
  busy: boolean
  onResume: () => void
}

function Status({ status }: { status: PlatformInvoice['status'] }) {
  if (status === 'void') return <StatusStamp tone="void">Dibatalkan</StatusStamp>
  return <StatusStamp tone={status === 'paid' ? 'paid' : 'waiting'}>{status === 'paid' ? 'Lunas' : 'Menunggu pembayaran'}</StatusStamp>
}

export default function InvoiceHistory({ invoices, resumableInvoiceId, busy, onResume }: InvoiceHistoryProps) {
  const { auth } = useAuth()
  const printer = usePlatformInvoicePrint((id) => getPlatformInvoiceDocument(auth?.token ?? '', id))
  function action(invoice: PlatformInvoice) {
    const number = platformInvoiceNumber(invoice)
    return <div className="flex flex-wrap gap-x-4 gap-y-2">
      {invoice.status === 'pending' && invoice.id === resumableInvoiceId && <TextButton disabled={busy} onClick={onResume} aria-label={`Lanjutkan pembayaran invoice ${number}`}>Lanjutkan pembayaran</TextButton>}
      <TextButton disabled={printer.printingId !== null} onClick={() => { void printer.print(invoice.id) }} aria-label={`Cetak invoice ${number}`}>{printer.printingId === invoice.id ? 'Menyiapkan...' : 'Cetak'}</TextButton>
    </div>
  }
  return (
    <GlassPanel className="flex min-h-0 min-w-0 flex-col" style={{ maxHeight: 480 }}>
      <h3 className="shrink-0 text-base font-semibold text-ink">Riwayat tagihan</h3>
      <ErrorMessage message={printer.error} className="mt-3" />
      {invoices.length === 0 ? <EmptyState card={false} title="Belum ada tagihan" description="Tagihan langganan PayLanggan akan ditampilkan di sini setelah dibuat." /> : <div tabIndex={0} role="region" aria-label="Riwayat tagihan langganan" className="mt-4 min-h-0 flex-1 overflow-y-auto focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand">
        <div className="hidden overflow-x-auto md:block">
          <table className="w-full text-left text-sm">
            <caption className="sr-only">Riwayat tagihan langganan PayLanggan</caption>
            <thead className="text-body"><tr>{['Tanggal', 'Nomor invoice', 'Jumlah', 'Status', 'Aksi'].map(label => <th key={label} scope="col" className="px-3 py-3 font-semibold">{label}</th>)}</tr></thead>
            <tbody>{invoices.map(invoice => <tr key={invoice.id} className="border-t border-slate-200 align-top dark:border-slate-700">
              <td className="px-3 py-4 text-body">{billingDate(invoice.created_at)}<p className="mt-2 text-xs">Periode: {billingDate(invoice.period_start)} – {billingDate(invoice.period_end)}</p><p className="mt-2 text-xs">Dibayar: {billingDate(invoice.paid_at)}</p></td>
              <td className="whitespace-nowrap px-3 py-4 font-mono text-ink" title={invoice.id}>{platformInvoiceNumber(invoice)}</td>
              <td className="whitespace-nowrap px-3 py-4 font-semibold text-ink">{formatCurrency(invoice.amount)}</td>
              <td className="px-3 py-4"><Status status={invoice.status} /></td><td className="px-3 py-4">{action(invoice)}</td>
            </tr>)}</tbody>
          </table>
        </div>
        <ul className="space-y-4 md:hidden">{invoices.map(invoice => <li key={invoice.id} className="rounded-xl border border-slate-200 p-4 dark:border-slate-700">
          <div className="flex flex-wrap items-center justify-between gap-2"><span className="font-mono font-semibold text-ink" title={invoice.id}>{platformInvoiceNumber(invoice)}</span><Status status={invoice.status} /></div>
          <p className="mt-4 font-semibold text-ink">{formatCurrency(invoice.amount)}</p>
          <dl className="mt-3 space-y-2 text-sm text-body"><div><dt className="inline">Tanggal: </dt><dd className="inline">{billingDate(invoice.created_at)}</dd></div><div><dt className="inline">Periode: </dt><dd className="inline">{billingDate(invoice.period_start)} – {billingDate(invoice.period_end)}</dd></div><div><dt className="inline">Dibayar: </dt><dd className="inline">{billingDate(invoice.paid_at)}</dd></div></dl>
          <div className="mt-3">{action(invoice)}</div>
        </li>)}</ul>
      </div>}
    </GlassPanel>
  )
}
