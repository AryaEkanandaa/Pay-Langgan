import { useCallback, useEffect, useState } from 'react'
import ConfirmDialog from '../../../components/ui/ConfirmDialog'
import { useConfirmAction } from '../../../hooks/useConfirmAction'
import TableSkeleton from '../../../components/ui/skeletons/TableSkeleton'
import SubmitButton from '../../../components/ui/SubmitButton'
import { useAuth } from '../../../context/AuthContext'
import {
  listPlans,
  createPlan,
  updatePlan,
  deletePlan,
  listProducts,
  ApiError,
  type Plan,
  type Product,
} from '../../../lib/api'
import { formatCurrency, billingCycleLabel } from '../../../lib/format'
import PlanFormModal from './PlanFormModal'

const PAGE_SIZE = 10

export default function PlansTab() {
  const { auth } = useAuth()
  const token = auth?.token

  const [plans, setPlans] = useState<Plan[]>([])
  const [products, setProducts] = useState<Product[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [copiedPlanId, setCopiedPlanId] = useState<string | null>(null)

  const [modalOpen, setModalOpen] = useState(false)
  const [editingPlan, setEditingPlan] = useState<Plan | null>(null)

  const loadPlans = useCallback(async () => {
    if (!token) return
    setIsLoading(true)
    setError(null)
    try {
      const result = await listPlans(token, { page, limit: PAGE_SIZE, search: search || undefined })
      // Deleting the last item of a page leaves it empty: go back to the last page that has items.
      if (result.items.length === 0 && page > 1) {
        setPage(Math.max(1, Math.ceil(result.total / PAGE_SIZE)))
        return
      }
      setPlans(result.items)
      setTotal(result.total)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal memuat data plan.')
    } finally {
      setIsLoading(false)
    }
  }, [token, page, search])

  useEffect(() => {
    loadPlans()
  }, [loadPlans])

  useEffect(() => {
    if (!token) return
    listProducts(token, { limit: 100 })
      .then((result) => setProducts(result.items))
      .catch(() => setProducts([]))
  }, [token])

  function productName(productId: string) {
    return products.find((product) => product.id === productId)?.name ?? '—'
  }

  function openCreateModal() {
    setEditingPlan(null)
    setModalOpen(true)
  }

  function openEditModal(plan: Plan) {
    setEditingPlan(plan)
    setModalOpen(true)
  }

  async function handleSubmit(values: {
    product_id: string
    name: string
    price: string
    billing_cycle: string
    trial_days: string
  }) {
    if (!token) return
    const payload = {
      product_id: values.product_id,
      name: values.name,
      price: Number(values.price),
      billing_cycle: values.billing_cycle,
      trial_days: Number(values.trial_days) || 0,
    }

    if (editingPlan) {
      await updatePlan(token, editingPlan.id, payload)
    } else {
      await createPlan(token, payload)
    }

    await loadPlans()
  }

  const deleteConfirm = useConfirmAction<Plan>()

  function handleDelete(plan: Plan) {
    deleteConfirm.ask(plan)
  }

  async function confirmDelete() {
    await deleteConfirm.run(async (plan) => {
      if (!token) return
      await deletePlan(token, plan.id)
      await loadPlans()
    }, 'Gagal menghapus plan.')
  }

  async function copyPlanId(plan: Plan) {
    try {
      await navigator.clipboard.writeText(String(plan.id))
      setCopiedPlanId(plan.id)
      setError(null)
    } catch {
      setError(`Tidak dapat menyalin otomatis. ID plan "${plan.name}" adalah ${plan.id}.`)
    }
  }

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  if (!auth) return null

  return (
    <div>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-4">
        <input
          type="search"
          placeholder="Cari plan..."
          value={search}
          onChange={(event) => {
            setPage(1)
            setSearch(event.target.value)
          }}
          className="doc-field border w-full max-w-xs rounded-[8px] px-4 py-2.5 text-[14px] text-ink placeholder:text-muted"
        />
        <SubmitButton
          type="button"
          onClick={openCreateModal}
          className="shrink-0"
          disabled={products.length === 0}
        >
          + Tambah Plan
        </SubmitButton>
      </div>

      {products.length === 0 && !isLoading && (
        <p className="mb-4 text-[13px] text-muted">
          Tambahkan produk terlebih dahulu sebelum membuat plan.
        </p>
      )}

      {error && <p className="mb-4 text-[13px] text-red-600">{error}</p>}

      {isLoading ? (
        <TableSkeleton columns={['Nama', 'Produk', 'Harga', 'Siklus', 'Trial', '']} />
      ) : plans.length === 0 ? (
        <div className="glass flex min-h-[200px] flex-col items-center justify-center rounded-2xl text-center">
          <p className="text-[14px] font-medium text-body">
            {search ? 'Tidak ada plan yang cocok.' : 'Belum ada plan.'}
          </p>
          {!search && products.length > 0 && (
            <button
              type="button"
              onClick={openCreateModal}
              className="mt-2 text-[13px] font-semibold text-brand hover:underline"
            >
              Tambah plan pertama
            </button>
          )}
        </div>
      ) : (
        <div className="glass overflow-hidden rounded-2xl">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[760px] text-left text-[13px]">
              <thead>
                <tr className="border-b border-white/50">
                  <th className="px-5 py-3 text-[11px] font-semibold text-muted">Nama</th>
                  <th className="px-5 py-3 text-[11px] font-semibold text-muted">Produk</th>
                  <th className="px-5 py-3 text-[11px] font-semibold text-muted">Harga</th>
                  <th className="px-5 py-3 text-[11px] font-semibold text-muted">Siklus</th>
                  <th className="px-5 py-3 text-[11px] font-semibold text-muted">Trial</th>
                  <th className="px-5 py-3" />
                </tr>
              </thead>
              <tbody>
                {plans.map((plan) => (
                  <tr key={plan.id} className="border-b border-white/30 last:border-0">
                    <td className="px-5 py-4 font-medium text-ink">
                      {plan.name}
                      <span className="mt-0.5 block select-all font-mono text-[11px] font-normal text-muted">ID {plan.id}</span>
                    </td>
                    <td className="px-5 py-4 text-body">{productName(plan.product_id)}</td>
                    <td className="px-5 py-4 text-body">{formatCurrency(plan.price)}</td>
                    <td className="px-5 py-4 text-body">
                      {billingCycleLabel[plan.billing_cycle] ?? plan.billing_cycle}
                    </td>
                    <td className="px-5 py-4 text-body">
                      {plan.trial_days > 0 ? `${plan.trial_days} hari` : '—'}
                    </td>
                    <td className="px-5 py-4 text-right">
                      <button
                        type="button"
                        onClick={() => copyPlanId(plan)}
                        aria-label={`Salin ID plan ${plan.name}`}
                        className="mr-3 whitespace-nowrap text-[13px] font-semibold text-brand hover:underline"
                      >
                        {copiedPlanId === plan.id ? 'ID tersalin' : 'Salin ID'}
                      </button>
                      <button
                        type="button"
                        onClick={() => openEditModal(plan)}
                        className="mr-3 text-[13px] font-semibold text-brand hover:underline"
                      >
                        Edit
                      </button>
                      <button
                        type="button"
                        onClick={() => handleDelete(plan)}
                        className="text-[13px] font-semibold text-red-600 hover:underline"
                      >
                        Hapus
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {!isLoading && plans.length > 0 && totalPages > 1 && (
        <div className="mt-4 flex items-center justify-between text-[13px] text-body">
          <span>
            Halaman {page} dari {totalPages} ({total} plan)
          </span>
          <div className="flex gap-2">
            <button
              type="button"
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              disabled={page <= 1}
              className="glass rounded-[8px] px-4 py-1.5 font-medium text-ink disabled:cursor-not-allowed disabled:opacity-50"
            >
              Sebelumnya
            </button>
            <button
              type="button"
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
              disabled={page >= totalPages}
              className="glass rounded-[8px] px-4 py-1.5 font-medium text-ink disabled:cursor-not-allowed disabled:opacity-50"
            >
              Berikutnya
            </button>
          </div>
        </div>
      )}

      <PlanFormModal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        onSubmit={handleSubmit}
        plan={editingPlan}
        products={products}
      />
      <ConfirmDialog
        open={deleteConfirm.open}
        onClose={deleteConfirm.close}
        onConfirm={() => { void confirmDelete() }}
        title="Hapus plan?"
        description={<>Plan <strong className="text-ink">{deleteConfirm.target?.name}</strong> akan dihapus. Plan tidak bisa dipilih lagi untuk langganan baru. Tindakan ini tidak bisa dibatalkan.</>}
        confirmLabel="Hapus"
        busy={deleteConfirm.busy}
        error={deleteConfirm.error}
      />
    </div>
  )
}
