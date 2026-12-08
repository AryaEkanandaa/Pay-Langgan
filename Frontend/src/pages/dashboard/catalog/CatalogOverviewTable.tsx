import { useState } from 'react'
import { Package } from 'lucide-react'
import DataTable, { tableCell, tableRow } from '../../../components/ui/DataTable'
import EmptyState from '../../../components/ui/EmptyState'
import Pagination from '../../../components/ui/Pagination'
import SearchInput from '../../../components/ui/SearchInput'
import StatusStamp from '../../../components/ui/StatusStamp'
import { textButtonClass } from '../../../components/ui/buttonStyles'
import { catalogStatus, pageRows, searchRows, type ProductRow } from '../../../lib/catalogTable'

const PAGE_SIZE = 10

interface CatalogOverviewTableProps {
  rows: ProductRow[]
  loading: boolean
  /** Opens the product in the card view. */
  onOpen: (productId: string) => void
}

/** The "Tabel" view of the catalog overview: one row per product. */
export default function CatalogOverviewTable({ rows, loading, onOpen }: CatalogOverviewTableProps) {
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const found = searchRows(rows, search, (row) => [row.product.name, row.service?.name])
  const shown = pageRows(found, page, PAGE_SIZE)

  return (
    <div>
      <SearchInput
        label="Cari produk atau layanan"
        placeholder="Cari produk atau layanan..."
        value={search}
        onChange={(event) => {
          setPage(1)
          setSearch(event.target.value)
        }}
        className="mb-4 w-full max-w-xs"
      />

      <DataTable
        loading={loading}
        rowCount={shown.items.length}
        minWidth={820}
        columns={[{ label: 'Produk' }, { label: 'Layanan' }, { label: 'Plan' }, { label: 'Harga' }, { label: 'Add-on' }, { label: 'Status' }]}
        empty={search
          ? <EmptyState title="Tidak ada produk yang cocok" description="Periksa lagi nama yang Anda cari." />
          : <EmptyState icon={Package} title="Belum ada produk" description="Buat produk beserta plan dan add-on-nya lewat tombol Buat produk." />}
      >
        {shown.items.map(({ product, service, planCount, prices, addOnCount }) => {
          const status = catalogStatus(product)
          return (
            <tr
              key={product.id}
              className={`${tableRow} cursor-pointer transition-colors hover:bg-brand/5 dark:hover:bg-white/5`}
              onClick={() => onOpen(product.id)}
            >
              <td className={tableCell}>
                {/* The row is clickable with a mouse; this button is the keyboard way in. */}
                <button
                  type="button"
                  onClick={(event) => {
                    event.stopPropagation()
                    onOpen(product.id)
                  }}
                  className={textButtonClass('brand', 'text-left font-semibold')}
                >
                  {product.name}
                </button>
              </td>
              <td className={`${tableCell} text-body`}>{service?.name ?? '—'}</td>
              <td className={`${tableCell} text-body`}>{planCount}</td>
              <td className={`${tableCell} whitespace-nowrap tabular-nums text-ink`}>{prices}</td>
              <td className={`${tableCell} text-body`}>{addOnCount}</td>
              <td className={tableCell}>
                <StatusStamp tone={status.tone}>{status.label}</StatusStamp>
              </td>
            </tr>
          )
        })}
      </DataTable>

      <Pagination page={shown.page} totalPages={shown.totalPages} total={found.length} noun="produk" onPage={setPage} />
    </div>
  )
}
