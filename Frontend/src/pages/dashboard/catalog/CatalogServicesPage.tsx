import { useState } from 'react'
import { Layers } from 'lucide-react'
import DashboardPageHeader from '../../../components/dashboard/DashboardPageHeader'
import ConfirmDialog from '../../../components/ui/ConfirmDialog'
import DataTable, { tableCell, tableRow } from '../../../components/ui/DataTable'
import EmptyState from '../../../components/ui/EmptyState'
import ErrorMessage from '../../../components/ui/ErrorMessage'
import Pagination from '../../../components/ui/Pagination'
import SearchInput from '../../../components/ui/SearchInput'
import SubmitButton from '../../../components/ui/SubmitButton'
import TextButton from '../../../components/ui/TextButton'
import { useAuth } from '../../../context/AuthContext'
import { useCatalogData } from '../../../hooks/useCatalogData'
import { useConfirmAction } from '../../../hooks/useConfirmAction'
import { createService, deleteService, updateService, type Service } from '../../../lib/api'
import { pageRows, searchRows, serviceRows } from '../../../lib/catalogTable'
import ServiceFormModal from './ServiceFormModal'

const PAGE_SIZE = 10

/** Every service in one table. */
export default function CatalogServicesPage() {
  const { auth } = useAuth()
  const token = auth?.token ?? ''
  const { data, error, reload } = useCatalogData()
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [form, setForm] = useState<{ service: Service | null } | null>(null)
  const removal = useConfirmAction<{ service: Service; productCount: number }>()

  const rows = searchRows(serviceRows(data?.services ?? [], data?.products ?? []), search, (row) => [row.service.name, row.service.description])
  const shown = pageRows(rows, page, PAGE_SIZE)

  async function save(values: { name: string; description: string }) {
    if (form?.service) await updateService(token, form.service.id, values)
    else await createService(token, values)
    await reload()
  }

  async function confirmRemoval() {
    await removal.run(async ({ service }) => {
      await deleteService(token, service.id)
      await reload()
    }, 'Gagal menghapus layanan.')
  }

  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader
        title="Layanan"
        description="Kelompok besar dari yang Anda jual. Setiap layanan berisi produk dan add-on."
        actions={<SubmitButton write type="button" onClick={() => setForm({ service: null })} disabled={!data}>+ Layanan baru</SubmitButton>}
      />

      <SearchInput
        label="Cari layanan"
        placeholder="Cari layanan..."
        value={search}
        onChange={(event) => {
          setPage(1)
          setSearch(event.target.value)
        }}
        className="mb-4 w-full max-w-xs"
      />

      <ErrorMessage message={error} className="mb-4" />

      <DataTable
        loading={!data && !error}
        rowCount={shown.items.length}
        minWidth={640}
        columns={[{ label: 'Nama' }, { label: 'Deskripsi' }, { label: 'Produk' }, { label: 'Aksi', hidden: true }]}
        empty={search
          ? <EmptyState title="Tidak ada layanan yang cocok" description="Periksa lagi nama yang Anda cari." />
          : <EmptyState icon={Layers} title="Belum ada layanan" action={<TextButton write onClick={() => setForm({ service: null })}>Tambah layanan pertama</TextButton>} />}
      >
        {shown.items.map(({ service, productCount }) => (
          <tr key={service.id} className={tableRow}>
            <td className={`${tableCell} font-semibold text-ink`}>{service.name}</td>
            <td className={`${tableCell} max-w-[360px] text-body`}>{service.description || <span className="text-muted">—</span>}</td>
            <td className={`${tableCell} text-body`}>{productCount > 0 ? `${productCount} produk` : 'Belum ada produk'}</td>
            <td className={`${tableCell} whitespace-nowrap text-right`}>
              <TextButton write onClick={() => setForm({ service })} className="mr-3">Edit</TextButton>
              {/* Deleting takes archived products along, so count those too. */}
              <TextButton write
                tone="danger"
                onClick={() => removal.ask({ service, productCount: (data?.products ?? []).filter((product) => product.service_id === service.id).length })}
              >
                Hapus
              </TextButton>
            </td>
          </tr>
        ))}
      </DataTable>

      <Pagination page={shown.page} totalPages={shown.totalPages} total={rows.length} noun="layanan" onPage={setPage} />

      <ServiceFormModal open={Boolean(form)} onClose={() => setForm(null)} onSubmit={save} service={form?.service ?? null} />
      <ConfirmDialog
        open={removal.open}
        onClose={removal.close}
        onConfirm={() => {
          void confirmRemoval()
        }}
        title="Hapus layanan?"
        description={
          <>
            Layanan <strong className="text-ink">{removal.target?.service.name}</strong>
            {(removal.target?.productCount ?? 0) > 0
              ? ` beserta ${removal.target?.productCount} produk di dalamnya, semua plan, dan semua add-on layanan ini akan dihapus.`
              : ' akan dihapus.'}{' '}
            Tindakan ini tidak bisa dibatalkan.
          </>
        }
        confirmLabel="Hapus"
        busy={removal.busy}
        error={removal.error}
      />
    </div>
  )
}
