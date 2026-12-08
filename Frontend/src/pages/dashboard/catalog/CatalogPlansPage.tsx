import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Tags } from 'lucide-react'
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
import { textButtonClass } from '../../../components/ui/buttonStyles'
import { useAuth } from '../../../context/AuthContext'
import { useCatalogData } from '../../../hooks/useCatalogData'
import { useConfirmAction } from '../../../hooks/useConfirmAction'
import { ApiError, createPlan, deletePlan, setCatalogArchived, updatePlan, type Plan } from '../../../lib/api'
import { isArchived } from '../../../lib/catalog'
import { catalogStatus, pageRows, planRows, searchRows } from '../../../lib/catalogTable'
import { formatCurrency } from '../../../lib/format'
import { savedPricingNotice } from '../../../lib/pricingApproval'
import PlanFormModal from './PlanFormModal'
import { perCycle } from './catalogStyles'

const PAGE_SIZE = 10

/** Every plan (price option) of every product in one table. */
export default function CatalogPlansPage() {
  const { auth } = useAuth()
  const token = auth?.token ?? ''
  const { data, error, reload } = useCatalogData()
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [form, setForm] = useState<{ plan: Plan | null } | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [message, setMessage] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const removal = useConfirmAction<Plan>()

  const products = data?.products ?? []
  const rows = searchRows(planRows(products, data?.plans ?? []), search, (row) => [row.plan.name, row.product?.name])
  const shown = pageRows(rows, page, PAGE_SIZE)

  async function toggleArchive(plan: Plan) {
    setBusy(plan.id)
    setMessage(null)
    try {
      await setCatalogArchived(token, 'plans', plan.id, !isArchived(plan))
      await reload()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.message : 'Gagal mengubah arsip plan.')
    } finally {
      setBusy(null)
    }
  }

  async function confirmRemoval() {
    await removal.run(async (plan) => {
      await deletePlan(token, plan.id)
      await reload()
    }, 'Gagal menghapus plan.')
  }

  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader
        title="Plan"
        description="Setiap plan adalah satu pilihan harga dari sebuah produk. Pelanggan berlangganan ke salah satunya."
        actions={
          <SubmitButton type="button" onClick={() => setForm({ plan: null })} disabled={!data || products.length === 0}>
            + Plan baru
          </SubmitButton>
        }
      />

      <SearchInput
        label="Cari plan"
        placeholder="Cari plan atau produk..."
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
        minWidth={820}
        columns={[{ label: 'Nama' }, { label: 'Produk' }, { label: 'Harga' }, { label: 'Trial' }, { label: 'Langganan' }, { label: 'Status' }, { label: 'Aksi', hidden: true }]}
        empty={search ? (
          <EmptyState title="Tidak ada plan yang cocok" description="Periksa lagi nama yang Anda cari." />
        ) : products.length === 0 ? (
          <EmptyState icon={Tags} title="Belum ada plan" description="Buat produk dulu, lalu tambahkan plan harganya." />
        ) : (
          <EmptyState icon={Tags} title="Belum ada plan" action={<TextButton onClick={() => setForm({ plan: null })}>Tambah plan pertama</TextButton>} />
        )}
      >
        {shown.items.map(({ plan, product }) => {
          const status = catalogStatus(plan)
          const archived = isArchived(plan)
          const rejected = plan.approval_status === 'rejected'
          return (
            <tr key={plan.id} className={tableRow}>
              <td className={`${tableCell} font-semibold text-ink`}>{plan.name}</td>
              <td className={tableCell}>
                {product ? (
                  <Link to={`/dashboard/katalog?produk=${product.id}&tampilan=kartu`} className={textButtonClass('brand')}>
                    {product.name}
                  </Link>
                ) : (
                  '—'
                )}
              </td>
              <td className={`${tableCell} whitespace-nowrap tabular-nums text-ink`}>
                {formatCurrency(plan.price)} <span className="text-muted">/ {perCycle[plan.billing_cycle] ?? plan.billing_cycle}</span>
              </td>
              <td className={`${tableCell} text-body`}>{plan.trial_days > 0 ? `${plan.trial_days} hari` : '—'}</td>
              <td className={`${tableCell} text-body`}>{plan.subscription_count > 0 ? `${plan.subscription_count} berjalan` : '—'}</td>
              <td className={tableCell}>
                <span className="flex flex-wrap gap-1.5">
                  <StatusStamp tone={status.tone}>{status.label}</StatusStamp>
                  <CatalogApprovalBadge item={plan} />
                </span>
              </td>
              <td className={`${tableCell} whitespace-nowrap text-right`}>
                {/* A plan refused by an admin can only be deleted. */}
                {!rejected && (
                  <>
                    <TextButton onClick={() => setForm({ plan })} className="mr-3">Edit</TextButton>
                    <TextButton onClick={() => void toggleArchive(plan)} disabled={busy === plan.id} className={plan.subscription_count === 0 ? 'mr-3' : ''}>
                      {archived ? 'Pulihkan' : 'Arsipkan'}
                    </TextButton>
                  </>
                )}
                {plan.subscription_count === 0 && (
                  <TextButton tone="danger" onClick={() => removal.ask(plan)}>Hapus</TextButton>
                )}
              </td>
            </tr>
          )
        })}
      </DataTable>

      <Pagination page={shown.page} totalPages={shown.totalPages} total={rows.length} noun="plan" onPage={setPage} />

      <PlanFormModal
        open={Boolean(form)}
        onClose={() => setForm(null)}
        plan={form?.plan ?? null}
        product={form?.plan ? (products.find((item) => item.id === form.plan?.product_id) ?? null) : null}
        products={products.filter((item) => !isArchived(item))}
        onSubmit={async (values) => {
          const payload = {
            product_id: values.product_id,
            name: values.name,
            price: Number(values.price),
            billing_cycle: values.billing_cycle,
            trial_days: Number(values.trial_days) || 0,
          }
          const saved = form?.plan ? await updatePlan(token, form.plan.id, payload) : await createPlan(token, payload)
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
        title="Hapus plan?"
        description={
          <>
            Plan <strong className="text-ink">{removal.target?.name}</strong> akan dihapus. Tindakan ini tidak bisa dibatalkan. Jika hanya ingin
            berhenti menjualnya, pilih arsipkan.
          </>
        }
        confirmLabel="Hapus"
        busy={removal.busy}
        error={removal.error}
      />
    </div>
  )
}
