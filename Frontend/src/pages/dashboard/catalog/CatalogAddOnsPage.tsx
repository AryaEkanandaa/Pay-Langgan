import { useState } from 'react'
import { PackagePlus } from 'lucide-react'
import DashboardPageHeader from '../../../components/dashboard/DashboardPageHeader'
import CatalogApprovalBadge from '../../../components/dashboard/CatalogApprovalBadge'
import ConfirmDialog from '../../../components/ui/ConfirmDialog'
import DataTable, { tableCell, tableRow } from '../../../components/ui/DataTable'
import EmptyState from '../../../components/ui/EmptyState'
import ErrorMessage, { NoticeMessage } from '../../../components/ui/ErrorMessage'
import Pagination from '../../../components/ui/Pagination'
import SearchInput from '../../../components/ui/SearchInput'
import StatusStamp from '../../../components/ui/StatusStamp'
import SubmitButton from '../../../components/ui/SubmitButton'
import TextButton from '../../../components/ui/TextButton'
import { useAuth } from '../../../context/AuthContext'
import { useCatalogData } from '../../../hooks/useCatalogData'
import { useConfirmAction } from '../../../hooks/useConfirmAction'
import { ApiError, createAddOn, deleteAddOn, setCatalogArchived, updateAddOn, type AddOn } from '../../../lib/api'
import { isArchived } from '../../../lib/catalog'
import { addOnRows, catalogStatus, pageRows, searchRows } from '../../../lib/catalogTable'
import { formatCurrency } from '../../../lib/format'
import { savedPricingNotice } from '../../../lib/pricingApproval'
import AddOnFormModal from './AddOnFormModal'
import { perCycle } from './catalogStyles'

const PAGE_SIZE = 10

/** Every add-on of every service in one table. */
export default function CatalogAddOnsPage() {
  const { auth } = useAuth()
  const token = auth?.token ?? ''
  const { data, error, reload } = useCatalogData()
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [form, setForm] = useState<{ addOn: AddOn | null } | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [message, setMessage] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const removal = useConfirmAction<AddOn>()

  const services = data?.services ?? []
  const rows = searchRows(addOnRows(services, data?.products ?? [], data?.addOns ?? []), search, (row) => [
    row.addOn.name,
    row.service?.name,
    ...row.products.map((product) => product.name),
  ])
  const shown = pageRows(rows, page, PAGE_SIZE)
  const editingService = form?.addOn ? services.find((service) => service.id === form.addOn?.service_id) : undefined

  async function toggleArchive(addOn: AddOn) {
    setBusy(addOn.id)
    setMessage(null)
    try {
      await setCatalogArchived(token, 'add-ons', addOn.id, !isArchived(addOn))
      await reload()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.message : 'Gagal mengubah arsip add-on.')
    } finally {
      setBusy(null)
    }
  }

  async function confirmRemoval() {
    await removal.run(async (addOn) => {
      await deleteAddOn(token, addOn.id)
      await reload()
    }, 'Gagal menghapus add-on.')
  }

  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader
        title="Add-on"
        description="Tambahan berbayar milik sebuah layanan. Satu add-on bisa dipakai di beberapa produk."
        actions={
          <SubmitButton type="button" onClick={() => setForm({ addOn: null })} disabled={!data || services.length === 0}>
            + Add-on baru
          </SubmitButton>
        }
      />

      <SearchInput
        label="Cari add-on"
        placeholder="Cari add-on, layanan, atau produk..."
        value={search}
        onChange={(event) => {
          setPage(1)
          setSearch(event.target.value)
        }}
        className="mb-4 w-full max-w-xs"
      />

      <ErrorMessage message={error ?? message} className="mb-4" />
      <NoticeMessage message={notice} className="mb-4" />

      <DataTable
        loading={!data && !error}
        rowCount={shown.items.length}
        minWidth={880}
        columns={[{ label: 'Nama' }, { label: 'Layanan' }, { label: 'Harga' }, { label: 'Dipakai di' }, { label: 'Langganan' }, { label: 'Status' }, { label: 'Aksi', hidden: true }]}
        empty={search ? (
          <EmptyState title="Tidak ada add-on yang cocok" description="Periksa lagi nama yang Anda cari." />
        ) : services.length === 0 ? (
          <EmptyState icon={PackagePlus} title="Belum ada add-on" description="Buat layanan dulu, lalu tambahkan add-on-nya." />
        ) : (
          <EmptyState icon={PackagePlus} title="Belum ada add-on" action={<TextButton onClick={() => setForm({ addOn: null })}>Tambah add-on pertama</TextButton>} />
        )}
      >
        {shown.items.map(({ addOn, service, products }) => {
          const status = catalogStatus(addOn)
          const archived = isArchived(addOn)
          const rejected = addOn.approval_status === 'rejected'
          return (
            <tr key={addOn.id} className={tableRow}>
              <td className={`${tableCell} font-semibold text-ink`}>{addOn.name}</td>
              <td className={`${tableCell} text-body`}>{service?.name ?? '—'}</td>
              <td className={`${tableCell} whitespace-nowrap tabular-nums text-ink`}>
                {formatCurrency(addOn.price)} <span className="text-muted">/ {perCycle[addOn.billing_cycle] ?? addOn.billing_cycle}</span>
              </td>
              <td className={`${tableCell} max-w-[240px] text-body`}>
                {products.length === 0 ? (
                  <span className="text-muted">Belum ditempel</span>
                ) : (
                  <span title={products.map((product) => product.name).join(', ')}>
                    {products.length === 1 ? products[0].name : `${products.length} produk`}
                  </span>
                )}
              </td>
              <td className={`${tableCell} text-body`}>{addOn.subscription_count > 0 ? `${addOn.subscription_count} berjalan` : '—'}</td>
              <td className={tableCell}>
                <span className="flex flex-wrap gap-1.5">
                  <StatusStamp tone={status.tone}>{status.label}</StatusStamp>
                  {!addOn.visible_in_checkout && <StatusStamp tone="muted">Tidak di checkout</StatusStamp>}
                  <CatalogApprovalBadge item={addOn} />
                </span>
              </td>
              <td className={`${tableCell} whitespace-nowrap text-right`}>
                {/* An add-on refused by an admin can only be deleted. */}
                {!rejected && (
                  <>
                    <TextButton onClick={() => setForm({ addOn })} className="mr-3">Edit</TextButton>
                    <TextButton onClick={() => void toggleArchive(addOn)} disabled={busy === addOn.id} className={addOn.subscription_count === 0 ? 'mr-3' : ''}>
                      {archived ? 'Pulihkan' : 'Arsipkan'}
                    </TextButton>
                  </>
                )}
                {addOn.subscription_count === 0 && (
                  <TextButton tone="danger" onClick={() => removal.ask(addOn)}>Hapus</TextButton>
                )}
              </td>
            </tr>
          )
        })}
      </DataTable>

      <Pagination page={shown.page} totalPages={shown.totalPages} total={rows.length} noun="add-on" onPage={setPage} />

      <AddOnFormModal
        open={Boolean(form)}
        onClose={() => setForm(null)}
        addOn={form?.addOn ?? null}
        serviceName={editingService?.name ?? ''}
        services={services}
        onSubmit={async (values) => {
          const payload = {
            name: values.name,
            price: Number(values.price),
            billing_cycle: values.billing_cycle,
            visible_in_checkout: values.visible_in_checkout,
          }
          const saved = form?.addOn ? await updateAddOn(token, form.addOn.id, payload) : await createAddOn(token, { ...payload, service_id: values.service_id })
          setNotice(savedPricingNotice(saved))
          await reload()
        }}
      />
      <ConfirmDialog
        open={removal.open}
        onClose={removal.close}
        onConfirm={() => {
          void confirmRemoval()
        }}
        title="Hapus add-on?"
        description={
          <>
            Add-on <strong className="text-ink">{removal.target?.name}</strong> akan dihapus dari layanan dan dari{' '}
            {removal.target?.attachments?.length ?? 0} produk yang memakainya. Tindakan ini tidak bisa dibatalkan.
          </>
        }
        confirmLabel="Hapus"
        busy={removal.busy}
        error={removal.error}
      />
    </div>
  )
}
