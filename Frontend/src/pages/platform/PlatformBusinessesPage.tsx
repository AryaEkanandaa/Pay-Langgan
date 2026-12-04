import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import AdminTable, { Pager, cell, formatDate, row } from '../../components/platform/AdminTable'
import Select from '../../components/ui/Select'
import StatusStamp from '../../components/ui/StatusStamp'
import { useAuth } from '../../context/AuthContext'
import { usePagedList } from '../../hooks/usePagedList'
import { listAdminBusinesses } from '../../lib/api'
import { formatCurrency } from '../../lib/format'
import { businessStanding, platformStatusFilters } from '../../lib/platformAdmin'

/** Every business on PayLanggan, for the Super Admin. */
export default function PlatformBusinessesPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState('')
  const [platformStatus, setPlatformStatus] = useState('')

  useEffect(() => {
    const timer = setTimeout(() => setSearch(searchInput.trim()), 300)
    return () => clearTimeout(timer)
  }, [searchInput])

  const list = usePagedList(
    token ? (page, signal) => listAdminBusinesses(token, { page, search, status, platform_status: platformStatus }, signal) : null,
    [token, search, status, platformStatus],
    'Daftar bisnis gagal dimuat.',
  )

  return (
    <div>
      <DashboardPageHeader title="Bisnis" description="Semua bisnis yang memakai PayLanggan, dengan status langganan dan aktivitasnya." />

      <div className="mb-4 flex flex-wrap items-end gap-3">
        <input
          aria-label="Cari nama bisnis atau email pemilik"
          type="search"
          value={searchInput}
          onChange={(event) => setSearchInput(event.target.value)}
          placeholder="Cari nama bisnis atau email..."
          className="doc-field w-full max-w-xs rounded-[8px] border px-4 py-2.5 text-[14px] text-ink placeholder:text-muted"
        />
        <div className="w-full sm:w-[180px]">
          <Select label="Status bisnis" hideLabel value={status} onChange={(event) => setStatus(event.target.value)}>
            <option value="">Semua status bisnis</option>
            <option value="active">Aktif</option>
            <option value="suspended">Ditangguhkan</option>
          </Select>
        </div>
        <div className="w-full sm:w-[220px]">
          <Select label="Status langganan" hideLabel value={platformStatus} onChange={(event) => setPlatformStatus(event.target.value)}>
            <option value="">Semua langganan</option>
            {platformStatusFilters.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
          </Select>
        </div>
      </div>

      {list.error && <p role="alert" className="mb-4 text-[13px] text-red-600">{list.error}</p>}

      <AdminTable
        loading={list.loading}
        rowCount={list.items.length}
        empty={search || status || platformStatus ? 'Tidak ada bisnis yang cocok dengan filter ini.' : 'Belum ada bisnis terdaftar.'}
        minWidth={940}
        columns={[{ label: 'Bisnis' }, { label: 'Terdaftar' }, { label: 'Status' }, { label: 'Aktif sampai' }, { label: 'Pelanggan', align: 'right' }, { label: 'Langganan aktif', align: 'right' }, { label: 'Pendapatan bulan ini', align: 'right' }]}
      >
        {list.items.map((business) => {
          const standing = businessStanding(business)
          return (
            <tr key={business.id} className={`${row} transition-colors hover:bg-white/30`}>
              <td className={cell}>
                <Link to={`/dashboard/platform/bisnis/${business.id}`} className="font-semibold text-ink hover:text-brand hover:underline">{business.name}</Link>
                <p className="mt-0.5 text-[12px] text-body">{business.owner_email ?? 'Tanpa admin'}</p>
              </td>
              <td className={`${cell} text-body`}>{formatDate(business.created_at)}</td>
              <td className={cell}><StatusStamp tone={standing.tone}>{standing.label}</StatusStamp></td>
              <td className={`${cell} text-body`}>{formatDate(business.paid_through)}</td>
              <td className={`${cell} tabular text-right text-ink`}>{business.customers.toLocaleString('id-ID')}</td>
              <td className={`${cell} tabular text-right text-ink`}>{business.active_subscriptions.toLocaleString('id-ID')}</td>
              <td className={`${cell} tabular text-right font-semibold text-ink`}>{formatCurrency(business.revenue_this_month)}</td>
            </tr>
          )
        })}
      </AdminTable>

      <Pager page={list.page} totalPages={list.totalPages} total={list.total} noun="bisnis" onPage={list.setPage} />
    </div>
  )
}
