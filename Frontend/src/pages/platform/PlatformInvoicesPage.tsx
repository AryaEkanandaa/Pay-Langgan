import { useState } from 'react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import ErrorMessage from '../../components/ui/ErrorMessage'
import Pagination from '../../components/ui/Pagination'
import MarkPaidDialog from '../../components/platform/MarkPaidDialog'
import PlatformInvoiceTable from '../../components/platform/PlatformInvoiceTable'
import Select from '../../components/ui/Select'
import { useAuth } from '../../context/AuthContext'
import { usePagedList } from '../../hooks/usePagedList'
import { listAdminPlatformInvoices, type AdminPlatformInvoice } from '../../lib/api'

/** What every business owes PayLanggan. */
export default function PlatformInvoicesPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const [status, setStatus] = useState('')
  const [paying, setPaying] = useState<AdminPlatformInvoice | null>(null)
  const list = usePagedList(
    token ? (page, signal) => listAdminPlatformInvoices(token, { page, status }, signal) : null,
    [token, status],
    'Tagihan platform gagal dimuat.',
  )
  if (!token) return null
  return (
    <div>
      <DashboardPageHeader title="Tagihan platform" description="Tagihan langganan PayLanggan (Rp 300.000 per bulan) untuk semua bisnis." />
      <div className="mb-4 w-full sm:w-[220px]">
        <Select label="Status tagihan" hideLabel value={status} onChange={(event) => setStatus(event.target.value)}>
          <option value="">Semua tagihan</option>
          <option value="pending">Menunggu bayar</option>
          <option value="overdue">Terlambat</option>
          <option value="paid">Lunas</option>
        </Select>
      </div>
      <ErrorMessage message={list.error} className="mb-4" />
      <PlatformInvoiceTable invoices={list.items} loading={list.loading} onMarkPaid={setPaying} showBusiness />
      <Pagination page={list.page} totalPages={list.totalPages} total={list.total} noun="tagihan" onPage={list.setPage} />
      <MarkPaidDialog token={token} invoice={paying} onClose={() => setPaying(null)} onDone={() => { setPaying(null); list.reload() }} />
    </div>
  )
}
