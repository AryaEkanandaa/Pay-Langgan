import { useCallback, useEffect, useRef, useState } from 'react'
import { Users } from 'lucide-react'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import { useConfirmAction } from '../../hooks/useConfirmAction'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import DataTable, { tableCell, tableRow } from '../../components/ui/DataTable'
import EmptyState from '../../components/ui/EmptyState'
import ErrorMessage from '../../components/ui/ErrorMessage'
import Pagination from '../../components/ui/Pagination'
import SearchInput from '../../components/ui/SearchInput'
import SubmitButton from '../../components/ui/SubmitButton'
import Select from '../../components/ui/Select'
import StatusStamp, { type StampTone } from '../../components/ui/StatusStamp'
import TextButton from '../../components/ui/TextButton'
import { useAuth } from '../../context/AuthContext'
import {
  listCustomers,
  createCustomer,
  updateCustomer,
  deleteCustomer,
  archiveCustomer,
  restoreCustomer,
  ApiError,
  type Customer,
  type CustomerArchiveFilter,
  type CustomerStatus,
} from '../../lib/api'
import { formatDate } from '../../lib/format'
import CustomerFormModal from './CustomerFormModal'

const PAGE_SIZE = 10
const customerStatus: Record<CustomerStatus, { label: string; tone: StampTone }> = {
  active: { label: 'Aktif', tone: 'paid' },
  trial: { label: 'Trial', tone: 'waiting' },
  prospect: { label: 'Calon pelanggan', tone: 'muted' },
  inactive: { label: 'Tidak aktif', tone: 'muted' },
}

export default function PelangganPage() {
  const { auth } = useAuth()
  const token = auth?.token
  // Finance may look up customers but not change them (backend write routes are admin/sales).
  const canEdit = auth?.user.role !== 'finance'

  const [customers, setCustomers] = useState<Customer[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState<CustomerStatus | ''>('')
  const [archived, setArchived] = useState<CustomerArchiveFilter>('')
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const loadVersion = useRef(0)

  const [modalOpen, setModalOpen] = useState(false)
  const [editingCustomer, setEditingCustomer] = useState<Customer | null>(null)

  const loadCustomers = useCallback(async () => {
    if (!token) return
    const version = ++loadVersion.current
    setIsLoading(true)
    setError(null)
    try {
      const result = await listCustomers(token, {
        page,
        limit: PAGE_SIZE,
        search: search || undefined,
        status: status || undefined,
        archived,
      })
      if (version === loadVersion.current) {
        // Deleting the last item of a page leaves it empty: go back to the last page that has items.
        if (result.items.length === 0 && page > 1) {
          setPage(Math.max(1, Math.ceil(result.total / PAGE_SIZE)))
          return
        }
        setCustomers(result.items)
        setTotal(result.total)
      }
    } catch (err) {
      if (version === loadVersion.current) setError(err instanceof ApiError ? err.message : 'Gagal memuat data pelanggan.')
    } finally {
      if (version === loadVersion.current) setIsLoading(false)
    }
  }, [token, page, search, status, archived])

  useEffect(() => {
    loadCustomers()
  }, [loadCustomers])

  function openCreateModal() {
    setEditingCustomer(null)
    setModalOpen(true)
  }

  function openEditModal(customer: Customer) {
    setEditingCustomer(customer)
    setModalOpen(true)
  }

  async function handleSubmit(values: { name: string; email: string; contact: string }) {
    if (!token) return
    const payload = {
      name: values.name,
      email: values.email || null,
      contact: values.contact || null,
    }

    if (editingCustomer) {
      await updateCustomer(token, editingCustomer.id, payload)
    } else {
      await createCustomer(token, payload)
    }

    await loadCustomers()
  }

  const deleteConfirm = useConfirmAction<Customer>()

  function handleDelete(customer: Customer) {
    deleteConfirm.ask(customer)
  }

  async function confirmDelete() {
    await deleteConfirm.run(async (customer) => {
      if (!token) return
      await deleteCustomer(token, customer.id)
      await loadCustomers()
    }, 'Gagal menghapus pelanggan.')
  }

  const archiveConfirm = useConfirmAction<Customer>()

  async function confirmArchive() {
    await archiveConfirm.run(async (customer) => {
      if (!token) return
      if (customer.archived_at) await restoreCustomer(token, customer.id)
      else await archiveCustomer(token, customer.id)
      await loadCustomers()
    }, archiveConfirm.target?.archived_at ? 'Gagal memulihkan pelanggan.' : 'Gagal mengarsipkan pelanggan.')
  }

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const archiving = archiveConfirm.target && !archiveConfirm.target.archived_at

  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader
        title="Pelanggan"
        description={canEdit ? 'Kelola data pelanggan bisnis Anda.' : 'Lihat data pelanggan bisnis Anda.'}
        actions={canEdit ? <SubmitButton write type="button" onClick={openCreateModal}>+ Tambah Pelanggan</SubmitButton> : undefined}
      />

      <div className="mb-4 flex flex-wrap items-end gap-4">
        <SearchInput
          label="Cari nama atau email pelanggan"
          placeholder="Cari nama atau email..."
          value={search}
          onChange={(event) => {
            setPage(1)
            setSearch(event.target.value)
          }}
        />
        <div className="w-full sm:w-56">
          <Select label="Status pelanggan" hideLabel value={status} onChange={(event) => { setStatus(event.target.value as CustomerStatus | ''); setPage(1) }}>
            <option value="">Semua pelanggan</option>
            <option value="active">Pelanggan aktif</option>
            <option value="trial">Trial</option>
            <option value="prospect">Calon pelanggan</option>
            <option value="inactive">Tidak aktif</option>
          </Select>
        </div>
        <div className="w-full sm:w-48">
          <Select label="Tampilkan arsip" hideLabel value={archived} onChange={(event) => { setArchived(event.target.value as CustomerArchiveFilter); setPage(1) }}>
            <option value="">Tidak diarsipkan</option>
            <option value="only">Diarsipkan</option>
          </Select>
        </div>
      </div>
      <p className="mb-4 text-[13px] text-body">
        {archived === 'only'
          ? 'Pelanggan arsip tidak muncul di daftar dan pilihan pelanggan, dan tidak bisa dibuatkan langganan baru. Riwayat invoice dan pembayarannya tetap tersimpan.'
          : 'Calon pelanggan belum memiliki langganan aktif. Trial ditampilkan terpisah dan belum termasuk MRR.'}
      </p>

      <ErrorMessage message={error} className="mb-4" />

      <DataTable
        loading={isLoading}
        rowCount={customers.length}
        minWidth={640}
        columns={[{ label: 'Nama' }, { label: 'Email' }, { label: 'Kontak' }, { label: 'Status' }, { label: 'Terdaftar' }, ...(canEdit ? [{ label: 'Aksi', hidden: true }] : [])]}
        empty={archived === 'only' && !search && !status
          ? <EmptyState title="Belum ada pelanggan yang diarsipkan" />
          : search || status || archived
          ? <EmptyState title="Tidak ada pelanggan yang cocok" description="Ubah kata kunci pencarian atau filter." />
          : <EmptyState icon={Users} title="Belum ada pelanggan" action={canEdit ? <TextButton write onClick={openCreateModal}>Tambah pelanggan pertama</TextButton> : undefined} />}
      >
        {customers.map((customer) => {
          const stamp = customerStatus[customer.status ?? 'prospect']
          return (
            <tr key={customer.id} className={tableRow}>
              <td className={`${tableCell} font-medium text-ink`}>{customer.name}</td>
              <td className={`${tableCell} text-body`}>{customer.email || '—'}</td>
              <td className={`${tableCell} text-body`}>{customer.contact || '—'}</td>
              <td className={tableCell}>
                {customer.archived_at
                  ? <StatusStamp tone="muted">Diarsipkan</StatusStamp>
                  : <StatusStamp tone={stamp.tone}>{stamp.label}</StatusStamp>}
              </td>
              <td className={`${tableCell} text-body`}>{formatDate(customer.created_at)}</td>
              {canEdit && (
                <td className={`${tableCell} whitespace-nowrap text-right`}>
                  <TextButton write onClick={() => openEditModal(customer)} className="mr-3">Edit</TextButton>
                  <TextButton write onClick={() => archiveConfirm.ask(customer)} className="mr-3">{customer.archived_at ? 'Pulihkan' : 'Arsipkan'}</TextButton>
                  <TextButton write tone="danger" onClick={() => handleDelete(customer)}>Hapus</TextButton>
                </td>
              )}
            </tr>
          )
        })}
      </DataTable>

      <Pagination page={page} totalPages={totalPages} total={total} noun="pelanggan" onPage={setPage} />

      <CustomerFormModal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        onSubmit={handleSubmit}
        customer={editingCustomer}
      />
      <ConfirmDialog
        open={deleteConfirm.open}
        onClose={deleteConfirm.close}
        onConfirm={() => { void confirmDelete() }}
        title="Hapus pelanggan?"
        description={<>Pelanggan <strong className="text-ink">{deleteConfirm.target?.name}</strong> akan dihapus permanen, termasuk metode pembayaran tersimpannya. Hanya pelanggan tanpa riwayat langganan yang bisa dihapus; pelanggan yang punya riwayat cukup diarsipkan. Tindakan ini tidak bisa dibatalkan.</>}
        confirmLabel="Hapus"
        busy={deleteConfirm.busy}
        error={deleteConfirm.error}
      />
      <ConfirmDialog
        open={archiveConfirm.open}
        onClose={archiveConfirm.close}
        onConfirm={() => { void confirmArchive() }}
        tone="primary"
        title={archiving ? 'Arsipkan pelanggan?' : 'Pulihkan pelanggan?'}
        description={archiving
          ? <>Pelanggan <strong className="text-ink">{archiveConfirm.target?.name}</strong> akan disembunyikan dari daftar dan pilihan pelanggan, dan tidak bisa dibuatkan langganan baru. Riwayat langganan, invoice, dan pembayarannya tetap tersimpan. Anda bisa memulihkannya kapan saja.</>
          : <>Pelanggan <strong className="text-ink">{archiveConfirm.target?.name}</strong> akan muncul lagi di daftar dan bisa dibuatkan langganan baru.</>}
        confirmLabel={archiving ? 'Arsipkan' : 'Pulihkan'}
        busy={archiveConfirm.busy}
        error={archiveConfirm.error}
      />
    </div>
  )
}
