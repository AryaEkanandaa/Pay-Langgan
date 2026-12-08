import { useCallback, useContext, useEffect, useState } from 'react'
import { BadgeCheck } from 'lucide-react'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import EmptyState from '../../components/ui/EmptyState'
import ErrorMessage, { SuccessMessage } from '../../components/ui/ErrorMessage'
import Pagination from '../../components/ui/Pagination'
import StatusStamp from '../../components/ui/StatusStamp'
import Tabs from '../../components/ui/Tabs'
import TextButton from '../../components/ui/TextButton'
import { useAuth } from '../../context/AuthContext'
import { useConfirmAction } from '../../hooks/useConfirmAction'
import { NavNotificationsContext } from '../../hooks/useNavNotifications'
import {
  ApiError,
  approvePricingApproval,
  listPricingApprovals,
  rejectPricingApproval,
  type ApprovalStatus,
  type PricingApproval,
} from '../../lib/api'
import { formatDate } from '../../lib/format'
import { approvalStatusStamp, canApprove, cancelReason, describePricingChange, pricingApprovalTitle, pricingDecisionText } from '../../lib/pricingApproval'

const PAGE_SIZE = 20

type Filter = ApprovalStatus | 'all'

const filters: ReadonlyArray<{ id: Filter; label: string }> = [
  { id: 'pending', label: 'Menunggu' },
  { id: 'approved', label: 'Disetujui' },
  { id: 'rejected', label: 'Ditolak' },
  { id: 'all', label: 'Semua' },
]

type Decision = { approval: PricingApproval; approve: boolean }

function ChangeTable({ approval }: { approval: PricingApproval }) {
  if (approval.change.kind === 'cancel') {
    const reason = cancelReason(approval)
    return <p className="mt-3 max-w-xl text-[13px] text-body">{reason ? `Alasan: ${reason}` : 'Tanpa alasan.'}</p>
  }
  const rows = describePricingChange(approval)
  const isNew = approval.change.kind === 'create'
  if (rows.length === 0) return null
  return (
    <table className="mt-3 w-full max-w-xl text-[13px]">
      <thead>
        <tr className="text-left text-muted">
          <th scope="col" className="py-1 pr-4 font-medium">Bagian</th>
          {!isNew && <th scope="col" className="py-1 pr-4 font-medium">Sekarang</th>}
          <th scope="col" className="py-1 font-medium">{isNew ? 'Nilai' : 'Diajukan'}</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((row) => (
          <tr key={row.field} className="border-t border-border">
            <td className="py-1.5 pr-4 text-body">{row.label}</td>
            {!isNew && <td className="py-1.5 pr-4 tabular-nums text-body">{row.before}</td>}
            <td className="py-1.5 font-semibold tabular-nums text-ink">{row.after}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

/**
 * Money changes and subscription cancellations made by sales. Admins approve
 * or reject them; sales follow their requests here.
 */
export default function PersetujuanHargaPage() {
  const { auth } = useAuth()
  const refreshNotifications = useContext(NavNotificationsContext)?.refresh
  const token = auth?.token
  const isAdmin = auth?.user.role === 'admin'

  const [filter, setFilter] = useState<Filter>('pending')
  const [page, setPage] = useState(1)
  const [items, setItems] = useState<PricingApproval[]>([])
  const [total, setTotal] = useState(0)
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const decision = useConfirmAction<Decision>()

  const load = useCallback(async () => {
    if (!token) return
    setIsLoading(true)
    setError(null)
    try {
      const result = await listPricingApprovals(token, { page, limit: PAGE_SIZE, status: filter === 'all' ? '' : filter })
      if (result.items.length === 0 && page > 1) {
        setPage(Math.max(1, Math.ceil(result.total / PAGE_SIZE)))
        return
      }
      setItems(result.items)
      setTotal(result.total)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal memuat pengajuan.')
    } finally {
      setIsLoading(false)
    }
  }, [token, page, filter])

  useEffect(() => {
    void load()
  }, [load])

  async function confirmDecision() {
    await decision.run(async ({ approval, approve }) => {
      if (!token) return
      if (approve) await approvePricingApproval(token, approval.id)
      else await rejectPricingApproval(token, approval.id)
      setSuccess(`${pricingApprovalTitle(approval)} ${approve ? 'disetujui' : 'ditolak'}.`)
      void refreshNotifications?.()
      await load()
    }, 'Gagal memproses pengajuan.')
  }

  if (!auth) return null
  const target = decision.target
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <div>
      <DashboardPageHeader
        title="Persetujuan"
        description={isAdmin
          ? 'Perubahan harga, diskon, kupon baru, dan pembatalan langganan dari tim sales. Semuanya berlaku setelah Anda setujui.'
          : 'Pengajuan harga, kupon, dan pembatalan langganan Anda. Admin yang menyetujui atau menolaknya.'}
      />

      <Tabs
        items={filters}
        value={filter}
        onChange={(next) => {
          setFilter(next)
          setPage(1)
          setSuccess(null)
        }}
        label="Status pengajuan"
        variant="segmented"
        className="mb-4"
      />

      <ErrorMessage message={error} className="mb-4" />
      <SuccessMessage message={success} className="mb-4" />

      {isLoading ? (
        <div className="glass rounded-[12px] p-5 text-[13px] text-body" role="status">Memuat pengajuan...</div>
      ) : items.length === 0 ? (
        <EmptyState
          icon={BadgeCheck}
          title={filter === 'pending' ? 'Tidak ada pengajuan yang menunggu' : 'Belum ada pengajuan'}
          description={filter === 'pending' ? 'Perubahan harga dan pembatalan langganan dari sales akan muncul di sini.' : undefined}
        />
      ) : (
        <ul className="space-y-3" aria-label="Pengajuan">
          {items.map((approval) => {
            const stamp = approvalStatusStamp[approval.status]
            const gone = approval.entity_name === null
            return (
              <li key={approval.id} className="glass rounded-[12px] p-5" aria-label={pricingApprovalTitle(approval)}>
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <h2 className="text-[15px] font-semibold text-ink">{pricingApprovalTitle(approval)}</h2>
                      <StatusStamp tone={stamp.tone}>{stamp.label}</StatusStamp>
                      {gone && <StatusStamp tone="muted">Item dihapus</StatusStamp>}
                    </div>
                    <p className="mt-1 text-[12px] text-muted">
                      Diajukan {approval.requested_by_name ?? 'anggota tim'} · {formatDate(approval.created_at, true)}
                      {approval.decided_at && ` · ${approval.status === 'approved' ? 'Disetujui' : 'Ditolak'} ${approval.decided_by_name ?? ''} ${formatDate(approval.decided_at, true)}`}
                    </p>
                  </div>
                  {isAdmin && approval.status === 'pending' && (
                    <div className="flex items-center gap-4">
                      <TextButton write tone="danger" onClick={() => decision.ask({ approval, approve: false })}>Tolak</TextButton>
                      {canApprove(approval) && (
                        <TextButton write onClick={() => decision.ask({ approval, approve: true })}>Setujui</TextButton>
                      )}
                    </div>
                  )}
                </div>
                <ChangeTable approval={approval} />
              </li>
            )
          })}
        </ul>
      )}

      <Pagination page={page} totalPages={totalPages} total={total} noun="pengajuan" onPage={setPage} />

      <ConfirmDialog
        open={decision.open}
        onClose={decision.close}
        onConfirm={() => { void confirmDecision() }}
        tone={target?.approve && target.approval.change.kind !== 'cancel' ? 'primary' : 'danger'}
        title={target?.approve
          ? target.approval.change.kind === 'cancel' ? 'Setujui pembatalan langganan?'
            : target.approval.change.kind === 'create' ? 'Setujui item baru?' : 'Setujui perubahan harga?'
          : 'Tolak pengajuan?'}
        description={target && (
          <><strong className="text-ink">{pricingApprovalTitle(target.approval)}</strong>. {pricingDecisionText(target.approval, target.approve)}</>
        )}
        confirmLabel={target?.approve ? 'Setujui' : 'Tolak'}
        busy={decision.busy}
        error={decision.error}
      >
        {target && <ChangeTable approval={target.approval} />}
      </ConfirmDialog>
    </div>
  )
}
