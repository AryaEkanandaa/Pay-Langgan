import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Package } from 'lucide-react'
import DashboardPageHeader from '../../../components/dashboard/DashboardPageHeader'
import ConfirmDialog from '../../../components/ui/ConfirmDialog'
import DataTable, { tableCell, tableRow } from '../../../components/ui/DataTable'
import EmptyState from '../../../components/ui/EmptyState'
import ErrorMessage, { NoticeMessage } from '../../../components/ui/ErrorMessage'
import Pagination from '../../../components/ui/Pagination'
import SearchInput from '../../../components/ui/SearchInput'
import StatusStamp from '../../../components/ui/StatusStamp'
import SubmitButton from '../../../components/ui/SubmitButton'
import TextButton from '../../../components/ui/TextButton'
import { textButtonClass } from '../../../components/ui/buttonStyles'
import { useAuth } from '../../../context/AuthContext'
import { useCatalogData } from '../../../hooks/useCatalogData'
import { useConfirmAction } from '../../../hooks/useConfirmAction'
import { ApiError, deleteProduct, setCatalogArchived, updateProduct, type Product } from '../../../lib/api'
import { isArchived, type QuickCreateResult } from '../../../lib/catalog'
import { catalogStatus, pageRows, productRows, searchRows } from '../../../lib/catalogTable'
import ProductFormModal from './ProductFormModal'
import QuickCreateModal from './QuickCreateModal'

const PAGE_SIZE = 10

/** Every product in one table. */
export default function CatalogProductsPage() {
  const { auth } = useAuth()
  const token = auth?.token ?? ''
  const { data, error, reload } = useCatalogData()
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<Product | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [message, setMessage] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const removal = useConfirmAction<Product>()

  const rows = searchRows(
    productRows(data?.services ?? [], data?.products ?? [], data?.plans ?? [], data?.addOns ?? []),
    search,
    (row) => [row.product.name, row.service?.name],
  )
  const shown = pageRows(rows, page, PAGE_SIZE)

  async function toggleArchive(product: Product) {
    setBusy(product.id)
    setMessage(null)
    try {
      await setCatalogArchived(token, 'products', product.id, !isArchived(product))
      await reload()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.message : 'Gagal mengubah arsip produk.')
    } finally {
      setBusy(null)
    }
  }

  async function handleCreated(result: QuickCreateResult) {
    await reload()
    setNotice(
      result.failed.length > 0
        ? `Produk tersimpan, tapi ${result.failed.length} plan atau add-on belum: ${result.failed.map((row) => `${row.name} (${row.message})`).join('; ')}.`
        : null,
    )
  }

  async function confirmRemoval() {
    await removal.run(async (product) => {
      await deleteProduct(token, product.id)
      await reload()
    }, 'Gagal menghapus produk.')
  }

  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader
        title="Produk"
        description="Semua produk dari setiap layanan. Buka produk untuk mengatur plan dan add-on-nya."
        actions={<SubmitButton type="button" onClick={() => setCreating(true)} disabled={!data}>+ Buat produk</SubmitButton>}
      />

      <SearchInput
        label="Cari produk"
        placeholder="Cari produk atau layanan..."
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
        columns={[{ label: 'Nama' }, { label: 'Layanan' }, { label: 'Plan' }, { label: 'Langganan' }, { label: 'Status' }, { label: 'Aksi', hidden: true }]}
        empty={search
          ? <EmptyState title="Tidak ada produk yang cocok" description="Periksa lagi nama yang Anda cari." />
          : <EmptyState icon={Package} title="Belum ada produk" action={<TextButton onClick={() => setCreating(true)}>Buat produk pertama</TextButton>} />}
      >
        {shown.items.map(({ product, service, planCount }) => {
          const status = catalogStatus(product)
          const archived = isArchived(product)
          return (
            <tr key={product.id} className={tableRow}>
              <td className={tableCell}>
                <Link to={`/dashboard/katalog?produk=${product.id}&tampilan=kartu`} className={textButtonClass('brand', 'font-semibold')}>
                  {product.name}
                </Link>
              </td>
              <td className={`${tableCell} text-body`}>{service?.name ?? '—'}</td>
              <td className={`${tableCell} text-body`}>{planCount > 0 ? `${planCount} plan` : 'Belum ada plan'}</td>
              <td className={`${tableCell} text-body`}>{product.subscription_count > 0 ? `${product.subscription_count} berjalan` : '—'}</td>
              <td className={tableCell}>
                <StatusStamp tone={status.tone}>{status.label}</StatusStamp>
              </td>
              <td className={`${tableCell} whitespace-nowrap text-right`}>
                <TextButton onClick={() => setEditing(product)} className="mr-3">Edit</TextButton>
                <TextButton onClick={() => void toggleArchive(product)} disabled={busy === product.id} className={product.subscription_count === 0 ? 'mr-3' : ''}>
                  {archived ? 'Pulihkan' : 'Arsipkan'}
                </TextButton>
                {product.subscription_count === 0 && (
                  <TextButton tone="danger" onClick={() => removal.ask(product)}>Hapus</TextButton>
                )}
              </td>
            </tr>
          )
        })}
      </DataTable>

      <Pagination page={shown.page} totalPages={shown.totalPages} total={rows.length} noun="produk" onPage={setPage} />

      {data && (
        <QuickCreateModal
          open={creating}
          onClose={() => setCreating(false)}
          services={data.services}
          defaultServiceId=""
          onCreated={handleCreated}
          onServicesChanged={reload}
        />
      )}
      <ProductFormModal
        open={Boolean(editing)}
        onClose={() => setEditing(null)}
        product={editing}
        services={data?.services ?? []}
        onSubmit={async (values) => {
          if (!editing) return
          await updateProduct(token, editing.id, values)
          await reload()
        }}
      />
      <ConfirmDialog
        open={removal.open}
        onClose={removal.close}
        onConfirm={() => {
          void confirmRemoval()
        }}
        title="Hapus produk?"
        description={
          <>
            Produk <strong className="text-ink">{removal.target?.name}</strong> beserta semua plan-nya akan dihapus. Add-on tetap ada di layanannya.
            Tindakan ini tidak bisa dibatalkan. Jika hanya ingin berhenti menjualnya, pilih arsipkan.
          </>
        }
        confirmLabel="Hapus"
        busy={removal.busy}
        error={removal.error}
      />
    </div>
  )
}
