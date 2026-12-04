import { useCallback, useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Plus } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import SubmitButton from '../../components/ui/SubmitButton'
import { useAuth } from '../../context/AuthContext'
import { listAddOns, listAll, listPlans, listProducts, listServices, ApiError, type AddOn, type Plan, type Product, type Service } from '../../lib/api'
import { countArchived, findCatalogGroup, findCatalogProduct, firstCatalogProduct, groupCatalog, type QuickCreateResult } from '../../lib/catalog'
import CatalogList from './catalog/CatalogList'
import ProductDetail from './catalog/ProductDetail'
import QuickCreateModal from './catalog/QuickCreateModal'
import ServiceAddOns from './catalog/ServiceAddOns'

interface CatalogData {
  services: Service[]
  products: Product[]
  plans: Plan[]
  addOns: AddOn[]
}

export default function KatalogPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const canWrite = auth?.user.role === 'admin' || auth?.user.role === 'sales'
  const [params, setParams] = useSearchParams()
  const selectedId = params.get('produk')
  const addOnServiceId = params.get('addon')
  const showArchived = params.get('arsip') === '1'

  const [data, setData] = useState<CatalogData | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)
  const [createServiceId, setCreateServiceId] = useState('')
  const [creatingService, setCreatingService] = useState(false)
  const [notice, setNotice] = useState<QuickCreateResult['failed']>([])

  const reload = useCallback(async () => {
    if (!token) return
    try {
      const [services, products, plans, addOns] = await Promise.all([
        listAll(token, listServices),
        listAll(token, listProducts),
        listAll(token, listPlans),
        listAll(token, listAddOns),
      ])
      setData({ services, products, plans, addOns })
      setError(null)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal memuat katalog.')
    }
  }, [token])

  useEffect(() => {
    void reload()
  }, [reload])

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
      <div className="mb-8 flex flex-wrap items-start justify-between gap-4">
        <DashboardPageHeader
          title="Katalog"
          description="Produk yang Anda jual, harga per plan, dan add-on yang bisa dipakai bersama."
          className="mb-0"
        />
        {canWrite && (
          <div className="flex flex-wrap gap-2">
            <SubmitButton type="button" variant="secondary" onClick={() => setCreatingService(true)} disabled={!data}>
              <Plus size={16} className="mr-1.5" aria-hidden="true" />
              Layanan baru
            </SubmitButton>
            <SubmitButton type="button" onClick={() => openCreate('')} disabled={!data}>
              <Plus size={16} className="mr-1.5" aria-hidden="true" />
              Buat produk
            </SubmitButton>
          </div>
        )}
      </div>

      {error && (
        <p role="alert" className="mb-4 text-[13px] text-red-600 dark:text-red-300">
          {error}{' '}
          <button type="button" onClick={() => void reload()} className="font-semibold underline">
            Coba lagi
          </button>
        </p>
      )}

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
                <SubmitButton type="button" className="mt-5" onClick={() => openCreate('')}>
                  Buat produk pertama
                </SubmitButton>
              )}
            </div>
          )
        )}
      </div>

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
