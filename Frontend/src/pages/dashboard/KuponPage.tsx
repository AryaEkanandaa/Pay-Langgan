import { useCallback, useEffect, useState } from 'react'
import { TicketPercent } from 'lucide-react'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import { useConfirmAction } from '../../hooks/useConfirmAction'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import DataTable, { tableCell, tableRow } from '../../components/ui/DataTable'
import EmptyState from '../../components/ui/EmptyState'
import ErrorMessage, { NoticeMessage } from '../../components/ui/ErrorMessage'
import Pagination from '../../components/ui/Pagination'
import SearchInput from '../../components/ui/SearchInput'
import StatusStamp from '../../components/ui/StatusStamp'
import SubmitButton from '../../components/ui/SubmitButton'
import TextButton from '../../components/ui/TextButton'
import { useAuth } from '../../context/AuthContext'
import {
  ApiError,
  createCoupon,
  deleteCoupon,
  listCoupons,
  updateCoupon,
  type Coupon,
  type CouponPayload,
} from '../../lib/api'
import { formatCurrency, formatDate } from '../../lib/format'
import { couponDurationLabel } from '../../lib/couponDuration'
import { couponHasPendingChange, couponStatus, pendingApprovalLabel, savedPricingNotice } from '../../lib/pricingApproval'
import CouponFormModal from './CouponFormModal'

const PAGE_SIZE = 10

export default function KuponPage() {
  const { auth } = useAuth()
  const token = auth?.token

  const [coupons, setCoupons] = useState<Coupon[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [modalOpen, setModalOpen] = useState(false)
  const [editingCoupon, setEditingCoupon] = useState<Coupon | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const loadCoupons = useCallback(async () => {
    if (!token) return
    setIsLoading(true)
    setError(null)
    try {
      const result = await listCoupons(token, {
        page,
        limit: PAGE_SIZE,
        search: search || undefined,
      })
      // Deleting the last item of a page leaves it empty: go back to the last page that has items.
      if (result.items.length === 0 && page > 1) {
        setPage(Math.max(1, Math.ceil(result.total / PAGE_SIZE)))
        return
      }
      setCoupons(result.items)
      setTotal(result.total)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal memuat data kupon.')
    } finally {
      setIsLoading(false)
    }
  }, [token, page, search])

  useEffect(() => {
    loadCoupons()
  }, [loadCoupons])

  function openCreateModal() {
    setEditingCoupon(null)
    setModalOpen(true)
  }

  function openEditModal(coupon: Coupon) {
    setEditingCoupon(coupon)
    setModalOpen(true)
  }

  async function handleSubmit(payload: CouponPayload) {
    if (!token) return
    const saved = editingCoupon
      ? await updateCoupon(token, editingCoupon.id, payload)
      : await createCoupon(token, payload)
    setNotice(savedPricingNotice(saved))
    await loadCoupons()
  }

  const deleteConfirm = useConfirmAction<Coupon>()

  function handleDelete(coupon: Coupon) {
    deleteConfirm.ask(coupon)
  }

  async function confirmDelete() {
    await deleteConfirm.run(async (coupon) => {
      if (!token) return
      await deleteCoupon(token, coupon.id)
      await loadCoupons()
    }, 'Gagal menghapus kupon.')
  }

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader
        title="Kupon"
        description="Buat dan kelola kode kupon diskon."
        actions={<SubmitButton write type="button" onClick={openCreateModal}>+ Tambah Kupon</SubmitButton>}
      />

      <SearchInput
        label="Cari kode kupon"
        placeholder="Cari kode kupon..."
        value={search}
        onChange={(event) => {
          setPage(1)
          setSearch(event.target.value)
        }}
        className="mb-4 w-full max-w-xs"
      />

      <ErrorMessage message={error} className="mb-4" />
      <NoticeMessage message={notice} className="mb-4" />

      <DataTable
        loading={isLoading}
        rowCount={coupons.length}
        columns={[{ label: 'Kode' }, { label: 'Diskon' }, { label: 'Durasi' }, { label: 'Kuota' }, { label: 'Berlaku sampai' }, { label: 'Status' }, { label: 'Aksi', hidden: true }]}
        empty={search
          ? <EmptyState title="Tidak ada kupon yang cocok" description="Periksa lagi kode yang Anda cari." />
          : <EmptyState icon={TicketPercent} title="Belum ada kupon" action={<TextButton write onClick={openCreateModal}>Tambah kupon pertama</TextButton>} />}
      >
        {coupons.map((coupon) => {
          const status = couponStatus(coupon)
          return (
            <tr key={coupon.id} className={tableRow}>
              <td className={`${tableCell} font-semibold tracking-wide text-ink`}>{coupon.code}</td>
              <td className={`${tableCell} text-body`}>
                {coupon.discount_type === 'percentage'
                  ? `${coupon.discount_value}%`
                  : formatCurrency(coupon.discount_value)}
              </td>
              <td className={`${tableCell} text-body`}>{couponDurationLabel(coupon.duration, coupon.duration_cycles)}</td>
              <td className={`${tableCell} text-body`}>
                {coupon.max_usage === null
                  ? `${coupon.used_count} / tidak terbatas`
                  : `${coupon.used_count} / ${coupon.max_usage}`}
              </td>
              <td className={`${tableCell} text-body`}>
                {coupon.expires_at
                  ? formatDate(coupon.expires_at)
                  : 'Tidak ada'}
              </td>
              <td className={tableCell}>
                <span className="flex flex-wrap gap-1.5">
                  <StatusStamp tone={status.tone}>{status.label}</StatusStamp>
                  {couponHasPendingChange(coupon) && (
                    <span title="Perubahan diskon menunggu persetujuan admin; diskon lama tetap berlaku.">
                      <StatusStamp tone="waiting">{pendingApprovalLabel}</StatusStamp>
                    </span>
                  )}
                </span>
              </td>
              <td className={`${tableCell} whitespace-nowrap text-right`}>
                {coupon.approval_status !== 'rejected' && (
                  <TextButton write onClick={() => openEditModal(coupon)} className="mr-3">Edit</TextButton>
                )}
                <TextButton write tone="danger" onClick={() => handleDelete(coupon)}>Hapus</TextButton>
              </td>
            </tr>
          )
        })}
      </DataTable>

      <Pagination page={page} totalPages={totalPages} total={total} noun="kupon" onPage={setPage} />

      <CouponFormModal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        onSubmit={handleSubmit}
        coupon={editingCoupon}
      />
      <ConfirmDialog
        open={deleteConfirm.open}
        onClose={deleteConfirm.close}
        onConfirm={() => { void confirmDelete() }}
        title="Hapus kupon?"
        description={<>Kupon <strong className="text-ink">{deleteConfirm.target?.code}</strong> akan dihapus dan tidak bisa dipasang lagi ke langganan atau checkout baru. Langganan yang sudah memakainya tetap mendapat diskon sesuai sisa jatahnya. Tindakan ini tidak bisa dibatalkan.</>}
        confirmLabel="Hapus"
        busy={deleteConfirm.busy}
        error={deleteConfirm.error}
      />
    </div>
  )
}
