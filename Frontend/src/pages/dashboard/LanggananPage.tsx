import { useCallback, useEffect, useRef, useState } from 'react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import StatusStamp from '../../components/ui/StatusStamp'
import { subscriptionStamp } from '../../lib/statusStamps'
import SubmitButton from '../../components/ui/SubmitButton'
import CreateSubscriptionModal from '../../components/subscription/CreateSubscriptionModal'
import SubscriptionDetailModal from '../../components/subscription/SubscriptionDetailModal'
import { useConfirmAction } from '../../hooks/useConfirmAction'
import Select from '../../components/ui/Select'
import TableSkeleton from '../../components/ui/skeletons/TableSkeleton'
import { useAuth } from '../../context/AuthContext'
import {
  ApiError,
  cancelSubscription,
  listSubscriptions,
  pauseSubscription,
  resumeSubscription,
  type Subscription,
  type SubscriptionStatus,
} from '../../lib/api'
import { formatCurrency } from '../../lib/format'

const PAGE_SIZE = 10

function formatDate(value: string | null) {
  return value ? new Date(value).toLocaleDateString('id-ID') : '—'
}

export default function LanggananPage() {
  const { auth } = useAuth()
  const token = auth?.token

  const [subscriptions, setSubscriptions] = useState<Subscription[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState<SubscriptionStatus | undefined>()
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [actionID, setActionID] = useState<string | null>(null)

  // Each load gets a number; an older response that arrives after a newer
  // search started is ignored instead of replacing the newer results.
  const latestRequest = useRef(0)

  const loadSubscriptions = useCallback(async () => {
    if (!token) return
    const requestID = ++latestRequest.current
    setIsLoading(true)
    setError(null)
    try {
      const result = await listSubscriptions(token, {
        page,
        limit: PAGE_SIZE,
        search: search || undefined,
        status,
      })
      if (requestID !== latestRequest.current) return
      // Deleting or cancelling the last item of a page leaves it empty: go back one page.
      if (result.items.length === 0 && page > 1) {
        setPage(Math.max(1, Math.ceil(result.total / PAGE_SIZE)))
        return
      }
      setSubscriptions(result.items)
      setTotal(result.total)
    } catch (err) {
      if (requestID !== latestRequest.current) return
      setError(err instanceof ApiError ? err.message : 'Gagal memuat data langganan.')
    } finally {
      if (requestID === latestRequest.current) setIsLoading(false)
    }
  }, [token, page, search, status])

  useEffect(() => {
    loadSubscriptions()
  }, [loadSubscriptions])

  function customerName(subscription: Subscription) {
    return subscription.customer_name || `Pelanggan #${subscription.customer_id}`
  }

  function planName(subscription: Subscription) {
    return subscription.plan_name || `Plan #${subscription.plan_id}`
  }

  const [detailID, setDetailID] = useState<string | null>(null)
  const [createOpen, setCreateOpen] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  const statusConfirm = useConfirmAction<{ subscription: Subscription; action: 'pause' | 'cancel' }>()
  const [reason, setReason] = useState('')

  async function handleAction(subscription: Subscription, action: 'pause' | 'resume' | 'cancel') {
    if (!token) return
    if (action === 'cancel' || action === 'pause') {
      setReason('')
      statusConfirm.ask({ subscription, action })
      return
    }
    setActionID(subscription.id)
    setError(null)
    try {
      await resumeSubscription(token, subscription.id)
      await loadSubscriptions()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal memperbarui status langganan.')
    } finally {
      setActionID(null)
    }
  }

  async function confirmStatusChange() {
    await statusConfirm.run(async ({ subscription, action }) => {
      if (!token) return
      setActionID(subscription.id)
      try {
        if (action === 'cancel') await cancelSubscription(token, subscription.id, reason.trim())
        else await pauseSubscription(token, subscription.id, reason.trim())
        await loadSubscriptions()
      } finally {
        setActionID(null)
      }
    }, 'Gagal memperbarui status langganan.')
  }


  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  if (!auth) return null

  return (
    <div>
      <div className="mb-8 flex flex-wrap items-start justify-between gap-4">
        <DashboardPageHeader
          title="Langganan"
          description="Pantau status dan siklus hidup langganan pelanggan."
        />
        <SubmitButton type="button" onClick={() => setCreateOpen(true)} className="shrink-0">
          + Buat Langganan
        </SubmitButton>
      </div>

      <div className="mb-4 flex flex-wrap items-center gap-3">
        <input
          type="search"
          placeholder="Cari pelanggan atau email..."
          value={search}
          onChange={(event) => {
            setPage(1)
            setSearch(event.target.value)
          }}
          className="doc-field border w-full max-w-xs rounded-[8px] px-4 py-2.5 text-[14px] text-ink placeholder:text-muted"
        />
        <Select
          aria-label="Filter status langganan"
          label="Filter status langganan"
          hideLabel
          value={status ?? ''}
          onChange={(event) => {
            setPage(1)
            setStatus((event.target.value || undefined) as SubscriptionStatus | undefined)
          }}
          className="w-full rounded-xl border border-white/60 bg-paper px-4 py-2.5 text-[14px] text-ink outline-none focus:border-brand/50 focus:ring-2 focus:ring-brand/30 sm:w-[180px]"
        >
          <option value="">Semua status</option>
          <option value="trial">Trial</option>
          <option value="pending">Menunggu pembayaran</option>
          <option value="active">Aktif</option>
          <option value="paused">Dijeda</option>
          <option value="cancelled">Dibatalkan</option>
        </Select>
      </div>

      {error && <p className="mb-4 text-[13px] text-red-600">{error}</p>}
      {notice && <p role="status" className="mb-4 text-[13px] text-emerald-700">{notice}</p>}

      {isLoading ? (
        <TableSkeleton columns={['Pelanggan', 'Plan', 'Status', 'Mulai', 'Tagihan Berikutnya', '']} />
      ) : subscriptions.length === 0 ? (
        <div className="glass flex min-h-[200px] items-center justify-center rounded-2xl text-center">
          <p className="text-[14px] font-medium text-body">
            {search || status ? 'Tidak ada langganan yang cocok.' : 'Belum ada langganan.'}
          </p>
        </div>
      ) : (
        <div className="glass overflow-hidden rounded-2xl">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[960px] text-left text-[13px]">
              <thead>
                <tr className="border-b border-white/50">
                  {['Pelanggan', 'Plan', 'Status', 'Mulai', 'Tagihan Berikutnya', 'Aksi'].map((heading) => (
                    <th
                      key={heading}
                      className="px-5 py-3 text-[11px] font-semibold text-muted"
                    >
                      {heading}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {subscriptions.map((subscription) => (
                  <tr key={subscription.id} className="border-b border-white/30 last:border-0">
                    <td className="px-5 py-4 font-medium text-ink">
                      {customerName(subscription)}
                    </td>
                    <td className="px-5 py-4 text-body">
                      <p>{planName(subscription)}</p>
                      {subscription.plan_price != null && (
                        <p className="mt-1 text-[12px] text-muted">
                          {formatCurrency(subscription.plan_price)}
                        </p>
                      )}
                    </td>
                    <td className="px-5 py-4">
                      <StatusStamp tone={subscriptionStamp[subscription.status]?.tone ?? 'info'}>{subscriptionStamp[subscription.status]?.label ?? subscription.status}</StatusStamp>
                      {subscription.status === 'pending' && subscription.checkout_status === 'expired' && (
                        <p className="mt-2 text-xs font-medium text-body">Checkout kedaluwarsa. Pembayaran dapat dilanjutkan dari invoice atau portal.</p>
                      )}
                    </td>
                    <td className="px-5 py-4 text-body">{formatDate(subscription.start_date)}</td>
                    <td className="px-5 py-4 text-body">
                      {formatDate(subscription.next_billing_date)}
                    </td>
                    <td className="px-5 py-4">
                      <div className="flex items-center justify-end gap-3">
                        <button
                          type="button"
                          onClick={() => setDetailID(subscription.id)}
                          className="text-[13px] font-semibold text-ink hover:underline"
                        >
                          Detail
                        </button>
                        {subscription.status === 'paused' && (
                          <button
                            type="button"
                            onClick={() => handleAction(subscription, 'resume')}
                            disabled={actionID === subscription.id}
                            className="text-[13px] font-semibold text-brand hover:underline disabled:opacity-50"
                          >
                            Lanjutkan
                          </button>
                        )}
                        {(subscription.status === 'active' || subscription.status === 'trial') && (
                          <button
                            type="button"
                            onClick={() => handleAction(subscription, 'pause')}
                            disabled={actionID === subscription.id}
                            className="text-[13px] font-semibold text-amber-700 hover:underline disabled:opacity-50"
                          >
                            Jeda
                          </button>
                        )}
                        {(subscription.status === 'pending' || subscription.status === 'active' || subscription.status === 'trial' || subscription.status === 'paused') && (
                          <button
                            type="button"
                            onClick={() => handleAction(subscription, 'cancel')}
                            disabled={actionID === subscription.id}
                            className="text-[13px] font-semibold text-red-600 hover:underline disabled:opacity-50"
                          >
                            Batalkan
                          </button>
                        )}
                        {actionID === subscription.id && <span className="text-muted">Memproses...</span>}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {!isLoading && subscriptions.length > 0 && totalPages > 1 && (
        <div className="mt-4 flex items-center justify-between text-[13px] text-body">
          <span>
            Halaman {page} dari {totalPages} ({total} langganan)
          </span>
          <div className="flex gap-2">
            <button
              type="button"
              onClick={() => setPage((current) => Math.max(1, current - 1))}
              disabled={page <= 1}
              className="glass rounded-[8px] px-4 py-1.5 font-medium text-ink disabled:cursor-not-allowed disabled:opacity-50"
            >
              Sebelumnya
            </button>
            <button
              type="button"
              onClick={() => setPage((current) => Math.min(totalPages, current + 1))}
              disabled={page >= totalPages}
              className="glass rounded-[8px] px-4 py-1.5 font-medium text-ink disabled:cursor-not-allowed disabled:opacity-50"
            >
              Berikutnya
            </button>
          </div>
        </div>
      )}
      <SubscriptionDetailModal
        subscriptionID={detailID}
        token={token ?? ''}
        canEdit
        canManagePayments={auth.user.role === 'admin'}
        onClose={() => setDetailID(null)}
        onChanged={() => { void loadSubscriptions() }}
      />
      <CreateSubscriptionModal
        open={createOpen}
        token={token ?? ''}
        onClose={() => setCreateOpen(false)}
        onCreated={(created) => {
          setCreateOpen(false)
          setNotice(created.status === 'trial'
            ? `Langganan ${created.customer?.name ?? ''} dibuat dengan masa trial.`
            : `Langganan ${created.customer?.name ?? ''} dibuat. Invoice pertama sudah terbit dan bisa ditagihkan dari halaman Invoice.`)
          setPage(1)
          void loadSubscriptions()
        }}
      />
      <ConfirmDialog
        open={statusConfirm.open}
        onClose={statusConfirm.close}
        onConfirm={() => { void confirmStatusChange() }}
        title={statusConfirm.target?.action === 'cancel' ? 'Batalkan langganan?' : 'Jeda langganan?'}
        description={statusConfirm.target?.action === 'cancel'
          ? <>Langganan <strong className="text-ink">{statusConfirm.target?.subscription.customer_name}</strong> akan dibatalkan dan tidak ditagih lagi. Tindakan ini tidak bisa dibatalkan.</>
          : <>Langganan <strong className="text-ink">{statusConfirm.target?.subscription.customer_name}</strong> akan dijeda. Penagihan berhenti sampai langganan dilanjutkan.</>}
        confirmLabel={statusConfirm.target?.action === 'cancel' ? 'Ya, batalkan' : 'Ya, jeda'}
        tone={statusConfirm.target?.action === 'cancel' ? 'danger' : 'primary'}
        busy={statusConfirm.busy}
        error={statusConfirm.error}
      >
        <label className="mt-4 block text-[13px] font-medium text-body">
          Alasan (opsional)
          <textarea
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            maxLength={500}
            rows={3}
            className="doc-field mt-1.5 block w-full rounded-[8px] px-3 py-2 text-[14px]"
          />
        </label>
      </ConfirmDialog>
    </div>
  )
}
