import { useMemo, useState } from 'react'
import { Archive, Layers, Pencil, Plus, Search, Trash2 } from 'lucide-react'
import ConfirmDialog from '../../../components/ui/ConfirmDialog'
import StatusStamp from '../../../components/ui/StatusStamp'
import { useConfirmAction } from '../../../hooks/useConfirmAction'
import { useAuth } from '../../../context/AuthContext'
import { createService, deleteService, updateService, type Service } from '../../../lib/api'
import { filterCatalog, isArchived, type CatalogGroup } from '../../../lib/catalog'
import ServiceFormModal from './ServiceFormModal'

interface CatalogListProps {
  groups: CatalogGroup[]
  loading: boolean
  selectedId: string | null
  onSelect: (productId: string) => void
  /** Service whose "Add-on bersama" view is open, if any. */
  addOnServiceId: string | null
  onSelectAddOns: (serviceId: string) => void
  showArchived: boolean
  onShowArchivedChange: (show: boolean) => void
  archivedCount: number
  canWrite: boolean
  onChanged: () => Promise<void>
  /** Opens "Buat produk" with this service already chosen. */
  onCreateProduct: (serviceId: string) => void
  /** Set to open the "new service" form from outside (the page header). */
  creatingService: boolean
  onCreatingServiceChange: (open: boolean) => void
}

const iconButton =
  'flex h-7 w-7 items-center justify-center rounded-[8px] text-muted transition-colors hover:bg-canvas hover:text-ink focus-visible:outline-2 focus-visible:outline-brand'

function countLabel(plans: number, addOns: number) {
  const parts = [plans > 0 ? `${plans} plan` : 'Belum ada plan']
  if (addOns > 0) parts.push(`${addOns} add-on`)
  return parts.join(' · ')
}

/** Products grouped by service; picking one opens it on the right. */
export default function CatalogList({
  groups,
  loading,
  selectedId,
  onSelect,
  addOnServiceId,
  onSelectAddOns,
  showArchived,
  onShowArchivedChange,
  archivedCount,
  canWrite,
  onChanged,
  onCreateProduct,
  creatingService,
  onCreatingServiceChange,
}: CatalogListProps) {
  const { auth } = useAuth()
  const [query, setQuery] = useState('')
  const [editing, setEditing] = useState<Service | null>(null)
  const deleteConfirm = useConfirmAction<Service>()
  const visible = useMemo(() => filterCatalog(groups, query), [groups, query])

  function reveal() {
    // Below the two-column layout the detail sits under the list: bring it into view.
    if (window.matchMedia('(max-width: 1023px)').matches) {
      requestAnimationFrame(() => document.getElementById('catalog-detail')?.scrollIntoView({ behavior: 'smooth', block: 'start' }))
    }
  }

  function pick(productId: string) {
    onSelect(productId)
    reveal()
  }

  function pickAddOns(serviceId: string) {
    onSelectAddOns(serviceId)
    reveal()
  }

  async function saveService(values: { name: string; description: string }) {
    if (!auth) return
    if (editing) await updateService(auth.token, editing.id, values)
    else await createService(auth.token, values)
    await onChanged()
  }

  function closeServiceForm() {
    setEditing(null)
    onCreatingServiceChange(false)
  }

  async function confirmDelete() {
    await deleteConfirm.run(async (service) => {
      if (!auth) return
      await deleteService(auth.token, service.id)
      await onChanged()
    }, 'Gagal menghapus layanan.')
  }

  const deleting = deleteConfirm.target
  const deletingCount = groups.find((group) => group.service.id === deleting?.id)?.products.length ?? 0

  return (
    <aside className="glass rounded-[12px] p-3" aria-label="Daftar produk">
      <label className="relative block">
        <span className="sr-only">Cari produk, plan, atau add-on</span>
        <Search size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" aria-hidden="true" />
        <input
          type="search"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Cari produk, plan, add-on"
          className="doc-field w-full rounded-[8px] border py-2 pl-9 pr-3 text-[13px] text-ink placeholder:text-muted"
        />
      </label>

      {loading ? (
        <div className="mt-3 space-y-2" aria-hidden="true">
          {[0, 1, 2, 3].map((row) => (
            <div key={row} className="h-12 animate-pulse rounded-[8px] bg-canvas" />
          ))}
        </div>
      ) : visible.length === 0 ? (
        <div className="px-2 py-8 text-center text-[13px] text-body">
          {query ? 'Tidak ada yang cocok dengan pencarian.' : 'Belum ada produk.'}
        </div>
      ) : (
        <div className="mt-3 space-y-4">
          {visible.map((group) => (
            <section key={group.service.id} aria-label={`Layanan ${group.service.name}`}>
              <div className="group flex items-center gap-1 px-2">
                <h2 className="min-w-0 flex-1 truncate text-[12px] font-semibold text-muted">{group.service.name}</h2>
                {canWrite && (
                  <span className="flex opacity-100 transition-opacity lg:opacity-0 lg:group-focus-within:opacity-100 lg:group-hover:opacity-100">
                    <button type="button" className={iconButton} onClick={() => setEditing(group.service)} aria-label={`Ubah layanan ${group.service.name}`}>
                      <Pencil size={13} />
                    </button>
                    <button type="button" className={iconButton} onClick={() => deleteConfirm.ask(group.service)} aria-label={`Hapus layanan ${group.service.name}`}>
                      <Trash2 size={13} />
                    </button>
                  </span>
                )}
              </div>
              {group.products.length === 0 && !canWrite && <p className="px-2 pt-1 text-[12px] text-muted">Belum ada produk.</p>}
              {group.products.length > 0 && (
                <ul className="mt-1 space-y-0.5">
                  {group.products.map((item) => {
                    const active = item.product.id === selectedId && !addOnServiceId
                    const archived = isArchived(item.product)
                    return (
                      <li key={item.product.id}>
                        <button
                          type="button"
                          onClick={() => pick(item.product.id)}
                          aria-current={active ? 'true' : undefined}
                          className={`flex w-full items-center gap-2 rounded-[8px] px-2.5 py-2 text-left transition-colors focus-visible:outline-2 focus-visible:outline-brand ${
                            active ? 'bg-brand/10 dark:bg-brand/20' : 'hover:bg-canvas'
                          } ${archived ? 'opacity-70' : ''}`}
                        >
                          <span className="min-w-0 flex-1">
                            <span className={`block truncate text-[14px] font-medium ${active ? 'text-brand dark:text-indigo-200' : 'text-ink'}`}>
                              {item.product.name}
                            </span>
                            <span className="block truncate text-[12px] text-muted">{countLabel(item.plans.length, item.addOns.length)}</span>
                          </span>
                          {archived ? (
                            <StatusStamp tone="muted">Diarsipkan</StatusStamp>
                          ) : (
                            item.product.status !== 'active' && <StatusStamp tone="muted">Nonaktif</StatusStamp>
                          )}
                        </button>
                      </li>
                    )
                  })}
                </ul>
              )}
              {(group.addOns.length > 0 || canWrite) && (
                <button
                  type="button"
                  onClick={() => pickAddOns(group.service.id)}
                  aria-current={addOnServiceId === group.service.id ? 'true' : undefined}
                  className={`mt-0.5 flex w-full items-center gap-2 rounded-[8px] px-2.5 py-1.5 text-left text-[13px] transition-colors focus-visible:outline-2 focus-visible:outline-brand ${
                    addOnServiceId === group.service.id ? 'bg-brand/10 text-brand dark:bg-brand/20 dark:text-indigo-200' : 'text-body hover:bg-canvas'
                  }`}
                >
                  <Layers size={14} aria-hidden="true" className="shrink-0" />
                  <span className="flex-1 truncate">Add-on bersama</span>
                  <span className="text-[12px] text-muted">{group.addOns.length}</span>
                </button>
              )}
              {canWrite && !query && (
                <button
                  type="button"
                  onClick={() => onCreateProduct(group.service.id)}
                  aria-label={`Buat produk di layanan ${group.service.name}`}
                  className="mt-1 flex w-full items-center gap-1.5 rounded-[8px] border border-dashed border-border px-2.5 py-1.5 text-left text-[13px] text-body transition-colors hover:border-brand hover:text-brand focus-visible:outline-2 focus-visible:outline-brand dark:hover:text-indigo-300"
                >
                  <Plus size={14} aria-hidden="true" className="shrink-0" />
                  <span className="truncate">{group.products.length > 0 ? `Produk di ${group.service.name}` : 'Produk pertama'}</span>
                </button>
              )}
            </section>
          ))}
        </div>
      )}

      {!loading && (archivedCount > 0 || showArchived) && (
        <button
          type="button"
          onClick={() => onShowArchivedChange(!showArchived)}
          aria-pressed={showArchived}
          className="mt-3 flex w-full items-center gap-2 rounded-[8px] px-2.5 py-1.5 text-left text-[13px] text-body transition-colors hover:bg-canvas focus-visible:outline-2 focus-visible:outline-brand"
        >
          <Archive size={14} aria-hidden="true" className="shrink-0" />
          <span className="flex-1">{showArchived ? 'Sembunyikan arsip' : 'Lihat arsip'}</span>
          <span className="text-[12px] text-muted">{archivedCount}</span>
        </button>
      )}

      {canWrite && !loading && (
        <button
          type="button"
          onClick={() => onCreatingServiceChange(true)}
          className="mt-4 flex w-full items-center justify-center gap-1.5 rounded-[8px] border border-dashed border-border px-3 py-2 text-[13px] font-semibold text-body transition-colors hover:border-brand hover:text-brand focus-visible:outline-2 focus-visible:outline-brand dark:hover:text-indigo-300"
        >
          <Plus size={15} aria-hidden="true" />
          Layanan baru
        </button>
      )}

      <ServiceFormModal open={Boolean(editing) || creatingService} onClose={closeServiceForm} onSubmit={saveService} service={editing} />
      <ConfirmDialog
        open={deleteConfirm.open}
        onClose={deleteConfirm.close}
        onConfirm={() => {
          void confirmDelete()
        }}
        title="Hapus layanan?"
        description={
          <>
            Layanan <strong className="text-ink">{deleting?.name}</strong>
            {deletingCount > 0
              ? ` beserta ${deletingCount} produk di dalamnya, semua plan, dan semua add-on layanan ini akan dihapus.`
              : ' akan dihapus.'}{' '}
            Tindakan ini tidak bisa dibatalkan.
          </>
        }
        confirmLabel="Hapus"
        busy={deleteConfirm.busy}
        error={deleteConfirm.error}
      />
    </aside>
  )
}
