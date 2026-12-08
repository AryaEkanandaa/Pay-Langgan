import { Link } from 'react-router-dom'
import DataTable, { tableCell as cell, tableRow as row } from '../ui/DataTable'
import StatusStamp from '../ui/StatusStamp'
import TextButton from '../ui/TextButton'
import ErrorMessage from '../ui/ErrorMessage'
import { useAuth } from '../../context/AuthContext'
import { getAdminPlatformInvoiceDocument, type AdminPlatformInvoice } from '../../lib/api'
import { usePlatformInvoicePrint } from '../billing/usePlatformInvoicePrint'
import { formatCurrency, formatDate } from '../../lib/format'
import { periodLabel, platformInvoiceStamp } from '../../lib/platformAdmin'
import { platformInvoiceNumber } from '../../lib/platformInvoice'

/** Invoices businesses owe PayLanggan, with a manual "mark paid" action. */
export default function PlatformInvoiceTable({ invoices, loading, onMarkPaid, showBusiness }: { invoices: AdminPlatformInvoice[]; loading: boolean; onMarkPaid: (invoice: AdminPlatformInvoice) => void; showBusiness: boolean }) {
  const columns = [
    ...(showBusiness ? [{ label: 'Bisnis' }] : []),
    { label: 'Periode' }, { label: 'Jatuh tempo' }, { label: 'Status' }, { label: 'Dibayar' }, { label: 'Jumlah', align: 'right' as const }, { label: 'Aksi', hidden: true },
  ]
  const { auth } = useAuth()
  const printer = usePlatformInvoicePrint((id) => getAdminPlatformInvoiceDocument(auth?.token ?? '', id))
  return (
    <>
    <ErrorMessage message={printer.error} className="mb-3" />
    <DataTable loading={loading} rowCount={invoices.length} empty="Tidak ada tagihan PayLanggan." columns={columns} minWidth={showBusiness ? 920 : 760}>
      {invoices.map((invoice) => {
        const stamp = platformInvoiceStamp(invoice)
        return (
          <tr key={invoice.id} className={row}>
            {showBusiness && (
              <td className={cell}>
                <Link to={`/dashboard/platform/bisnis/${invoice.business_id}`} className="font-semibold text-ink hover:text-brand hover:underline">{invoice.business_name}</Link>
              </td>
            )}
            <td className={`${cell} text-ink`}>{periodLabel(invoice.period_start, invoice.period_end)}<p className="mt-1 font-mono text-[12px] text-body" title={invoice.id}>{platformInvoiceNumber(invoice)}</p></td>
            <td className={`${cell} text-body`}>{formatDate(invoice.due_date)}</td>
            <td className={cell}>
              <StatusStamp tone={stamp.tone}>{stamp.label}</StatusStamp>
              {invoice.charge_status === 'review_required' && <p className="mt-1 text-[12px] text-waiting dark:text-amber-300">Autopay perlu ditinjau</p>}
              {invoice.checkout_pending && invoice.status === 'pending' && <p className="mt-1 text-[12px] text-body">Link checkout terbuka</p>}
            </td>
            <td className={`${cell} text-body`}>{formatDate(invoice.paid_at, true)}</td>
            <td className={`${cell} tabular text-right font-semibold text-ink`}>{formatCurrency(invoice.amount)}</td>
            <td className={`${cell} text-right`}>
              <div className="flex justify-end gap-4 whitespace-nowrap">
                <TextButton disabled={printer.printingId !== null} onClick={() => { void printer.print(invoice.id) }} aria-label={`Cetak invoice ${platformInvoiceNumber(invoice)}`}>{printer.printingId === invoice.id ? 'Menyiapkan...' : 'Cetak'}</TextButton>
                {invoice.status === 'pending' && (
                  <TextButton onClick={() => onMarkPaid(invoice)}>Tandai lunas</TextButton>
                )}
              </div>
            </td>
          </tr>
        )
      })}
    </DataTable>
    </>
  )
}
