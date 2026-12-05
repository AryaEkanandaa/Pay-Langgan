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
  ApiError,
  type Customer,
  type CustomerStatus,
} from '../../lib/api'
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

  const [customers, setCustomers] = useState<Customer[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState<CustomerStatus | ''>('')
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
  }, [token, page, search, status])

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

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader
        title="Pelanggan"
        description="Kelola data pelanggan bisnis Anda."
        actions={<SubmitButton type="button" onClick={openCreateModal}>+ Tambah Pelanggan</SubmitButton>}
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
      </div>
      <p className="mb-4 text-[13px] text-body">Calon pelanggan belum memiliki langganan aktif. Trial ditampilkan terpisah dan belum termasuk MRR.</p>

      <ErrorMessage message={error} className="mb-4" />

      <DataTable
        loading={isLoading}
        rowCount={customers.length}
        minWidth={640}
        columns={[{ label: 'Nama' }, { label: 'Email' }, { label: 'Kontak' }, { label: 'Status' }, { label: 'Terdaftar' }, { label: 'Aksi', hidden: true }]}
        empty={search || status
          ? <EmptyState title="Tidak ada pelanggan yang cocok" description="Ubah kata kunci pencarian atau filter status." />
          : <EmptyState icon={Users} title="Belum ada pelanggan" action={<TextButton onClick={openCreateModal}>Tambah pelanggan pertama</TextButton>} />}
      >
        {customers.map((customer) => {
          const stamp = customerStatus[customer.status ?? 'prospect']
          return (
            <tr key={customer.id} className={tableRow}>
              <td className={`${tableCell} font-medium text-ink`}>{customer.name}</td>
              <td className={`${tableCell} text-body`}>{customer.email || '—'}</td>
              <td className={`${tableCell} text-body`}>{customer.contact || '—'}</td>
              <td className={tableCell}><StatusStamp tone={stamp.tone}>{stamp.label}</StatusStamp></td>
              <td className={`${tableCell} text-body`}>{new Date(customer.created_at).toLocaleDateString('id-ID')}</td>
              <td className={`${tableCell} whitespace-nowrap text-right`}>
                <TextButton onClick={() => openEditModal(customer)} className="mr-3">Edit</TextButton>
                <TextButton tone="danger" onClick={() => handleDelete(customer)}>Hapus</TextButton>
              </td>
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
        description={<>Pelanggan <strong className="text-ink">{deleteConfirm.target?.name}</strong> akan dihapus. Semua langganan dan metode pembayaran tersimpan milik pelanggan ini ikut terhapus. Tindakan ini tidak bisa dibatalkan.</>}
        confirmLabel="Hapus"
        busy={deleteConfirm.busy}
        error={deleteConfirm.error}
      />
    </div>
  )
}
