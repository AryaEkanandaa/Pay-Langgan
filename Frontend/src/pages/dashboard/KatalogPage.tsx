import { useCallback, useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Plus } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import SubmitButton from '../../components/ui/SubmitButton'
import { useAuth } from '../../context/AuthContext'
import { useCatalogData } from '../../hooks/useCatalogData'
import { countArchived, findCatalogGroup, findCatalogProduct, firstCatalogProduct, groupCatalog, type QuickCreateResult } from '../../lib/catalog'
import { CATALOG_VIEW_KEY, catalogView, productRows, type CatalogView } from '../../lib/catalogTable'
import CatalogList from './catalog/CatalogList'
import CatalogOverviewTable from './catalog/CatalogOverviewTable'
import CatalogViewSwitch from './catalog/CatalogViewSwitch'
import ProductDetail from './catalog/ProductDetail'
import QuickCreateModal from './catalog/QuickCreateModal'
import ServiceAddOns from './catalog/ServiceAddOns'
import { textButtonClass } from '../../components/ui/buttonStyles'

/** The catalog overview: everything sold, as cards (list + detail) or as one table. */
export default function KatalogPage() {
  const { auth } = useAuth()
  const canWrite = auth?.user.role === 'admin' || auth?.user.role === 'sales'
  const [params, setParams] = useSearchParams()
  const selectedId = params.get('produk')
  const addOnServiceId = params.get('addon')
  const showArchived = params.get('arsip') === '1'
  const viewParam = params.get('tampilan')
  const view = catalogView(viewParam, localStorage.getItem(CATALOG_VIEW_KEY))

  const { data, error, reload } = useCatalogData()
  const [creating, setCreating] = useState(false)
  const [createServiceId, setCreateServiceId] = useState('')
  const [creatingService, setCreatingService] = useState(false)
  const [notice, setNotice] = useState<QuickCreateResult['failed']>([])

  // A view in the URL (e.g. a link from the Produk page) becomes the remembered one.
  useEffect(() => {
    if (viewParam === 'kartu' || viewParam === 'tabel') localStorage.setItem(CATALOG_VIEW_KEY, viewParam)
  }, [viewParam])

  const groups = useMemo(
    () => (data ? groupCatalog(data.services, data.products, data.plans, data.addOns, showArchived) : []),
    [data, showArchived],
  )
  const archivedCount = data ? countArchived(data.products, data.plans, data.addOns) : 0
  const addOnGroup = findCatalogGroup(groups, addOnServiceId)
  const selected = addOnGroup ? null : (findCatalogProduct(groups, selectedId) ?? firstCatalogProduct(groups))
  const selectedGroup = selected ? findCatalogGroup(groups, selected.product.service_id) : null

  const navigate = useCallback(
    (next: { produk?: string; addon?: string; arsip?: boolean }) => {
      setNotice([])
      const query: Record<string, string> = {}
      if (next.produk) query.produk = next.produk
      if (next.addon) query.addon = next.addon
      if (next.arsip) query.arsip = '1'
      setParams(query, { replace: true })
    },
    [setParams],
  )
  const select = useCallback(
    (productId: string | null) => navigate({ produk: productId ?? undefined, arsip: showArchived }),
    [navigate, showArchived],
  )

  const tableRows = useMemo(
    () => (data ? productRows(data.services, data.products, data.plans, data.addOns) : []),
    [data],
  )

  function changeView(next: CatalogView, productId?: string) {
    localStorage.setItem(CATALOG_VIEW_KEY, next)
    setNotice([])
    const query: Record<string, string> = { tampilan: next }
    if (productId) query.produk = productId
    setParams(query, { replace: !productId })
  }

  function openCreate(serviceId: string) {
    setCreateServiceId(serviceId)
    setCreating(true)
  }

  async function handleCreated(result: QuickCreateResult) {
    await reload()
    if (result.productId) select(result.productId)
    setNotice(result.failed)
  }

  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader
        title="Katalog"
        description="Produk yang Anda jual, harga per plan, dan add-on yang bisa dipakai bersama."
        actions={canWrite && (
          <>
            {/* The service form lives in the card view's list. */}
            {view === 'kartu' && (
              <SubmitButton write type="button" variant="secondary" onClick={() => setCreatingService(true)} disabled={!data}>
                <Plus size={16} aria-hidden="true" />
                Layanan baru
              </SubmitButton>
            )}
            <SubmitButton write type="button" onClick={() => openCreate('')} disabled={!data}>
              <Plus size={16} aria-hidden="true" />
              Buat produk
            </SubmitButton>
          </>
        )}
      />

      {error && (
        <p role="alert" className="mb-4 text-[13px] text-red-600 dark:text-red-300">
          {error}{' '}
          <button type="button" onClick={() => void reload()} className={textButtonClass('danger', 'underline')}>
            Coba lagi
          </button>
        </p>
      )}

      <div className="mb-5">
        <CatalogViewSwitch value={view} onChange={(next) => changeView(next)} />
      </div>

      {view === 'tabel' ? (
        <CatalogOverviewTable rows={tableRows} loading={!data && !error} onOpen={(productId) => changeView('kartu', productId)} />
      ) : (
        <div className="grid items-start gap-6 lg:grid-cols-[300px_minmax(0,1fr)]">
          <CatalogList
            groups={groups}
            loading={!data && !error}
            selectedId={selected?.product.id ?? null}
            onSelect={select}
            addOnServiceId={addOnGroup?.service.id ?? null}
            onSelectAddOns={(serviceId) => navigate({ addon: serviceId, arsip: showArchived })}
            showArchived={showArchived}
            onShowArchivedChange={(show) => navigate({ produk: selected?.product.id, addon: addOnGroup?.service.id, arsip: show })}
            archivedCount={archivedCount}
            canWrite={canWrite}
            onChanged={reload}
            onCreateProduct={openCreate}
            creatingService={creatingService}
            onCreatingServiceChange={setCreatingService}
          />
          {addOnGroup ? (
            <ServiceAddOns key={addOnGroup.service.id} group={addOnGroup} canWrite={canWrite} onChanged={reload} onOpenProduct={select} />
          ) : selected && selectedGroup ? (
            <ProductDetail
              key={selected.product.id}
              item={selected}
              group={selectedGroup}
              services={data?.services ?? []}
              canWrite={canWrite}
              notice={notice}
              onDismissNotice={() => setNotice([])}
              onChanged={reload}
              onDeleted={() => {
                select(null)
                void reload()
              }}
            />
          ) : (
            data && (
              <div className="glass flex min-h-[260px] flex-col items-center justify-center rounded-[12px] p-8 text-center">
                <h2 className="text-[15px] font-semibold text-ink">Belum ada produk</h2>
                <p className="mt-2 max-w-sm text-[13px] text-body">
                  Buat produk beserta plan dan add-on-nya dalam satu langkah. Setelah itu produk langsung bisa dipakai untuk langganan.
                </p>
                {canWrite && (
                  <SubmitButton write type="button" className="mt-5" onClick={() => openCreate('')}>
                    Buat produk pertama
                  </SubmitButton>
                )}
              </div>
            )
          )}
        </div>
      )}

      {data && (
        <QuickCreateModal
          open={creating}
          onClose={() => setCreating(false)}
          services={data.services}
          defaultServiceId={createServiceId || (selected?.product.service_id ?? '')}
          onCreated={handleCreated}
          onServicesChanged={reload}
        />
      )}
    </div>
  )
}
