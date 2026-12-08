import { useCallback, useEffect, useRef, useState } from 'react'
import { Repeat } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import StatusStamp from '../../components/ui/StatusStamp'
import { subscriptionStamp } from '../../lib/statusStamps'
import SubmitButton from '../../components/ui/SubmitButton'
import CreateSubscriptionModal from '../../components/subscription/CreateSubscriptionModal'
import SubscriptionDetailModal from '../../components/subscription/SubscriptionDetailModal'
import { useConfirmAction } from '../../hooks/useConfirmAction'
import DataTable, { tableCell, tableRow } from '../../components/ui/DataTable'
import EmptyState from '../../components/ui/EmptyState'
import ErrorMessage, { SuccessMessage } from '../../components/ui/ErrorMessage'
import Pagination from '../../components/ui/Pagination'
import SearchInput from '../../components/ui/SearchInput'
import Select from '../../components/ui/Select'
import TextButton from '../../components/ui/TextButton'
import Textarea from '../../components/ui/Textarea'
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
import { formatCurrency, formatDate as formatDateText } from '../../lib/format'
import { cancelSubscriptionCopy } from '../../lib/pricingApproval'

const PAGE_SIZE = 10

function formatDate(value: string | null) {
  return formatDateText(value)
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
  // Sales ask for a cancellation; an admin cancels right away.
  const cancelCopy = cancelSubscriptionCopy(auth?.user.role)
  const isSales = auth?.user.role === 'sales'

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
        if (action === 'cancel') {
          await cancelSubscription(token, subscription.id, reason.trim())
          setNotice(cancelCopy.done(customerName(subscription)))
        } else await pauseSubscription(token, subscription.id, reason.trim())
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
      <DashboardPageHeader
        title="Langganan"
        description="Pantau status dan siklus hidup langganan pelanggan."
        actions={<SubmitButton write type="button" onClick={() => setCreateOpen(true)}>+ Buat Langganan</SubmitButton>}
      />

      <div className="mb-4 flex flex-wrap items-center gap-3">
        <SearchInput
          label="Cari pelanggan atau email"
          placeholder="Cari pelanggan atau email..."
          value={search}
          onChange={(event) => {
            setPage(1)
            setSearch(event.target.value)
          }}
        />
        <div className="w-full sm:w-[200px]">
          <Select
            label="Filter status langganan"
            hideLabel
            value={status ?? ''}
            onChange={(event) => {
              setPage(1)
              setStatus((event.target.value || undefined) as SubscriptionStatus | undefined)
            }}
          >
            <option value="">Semua status</option>
            <option value="trial">Trial</option>
            <option value="pending">Menunggu pembayaran</option>
            <option value="active">Aktif</option>
            <option value="paused">Dijeda</option>
            <option value="cancelled">Dibatalkan</option>
          </Select>
        </div>
      </div>

      <ErrorMessage message={error} className="mb-4" />
      <SuccessMessage message={notice} className="mb-4" />

      <DataTable
        loading={isLoading}
        rowCount={subscriptions.length}
        minWidth={960}
        columns={[{ label: 'Pelanggan' }, { label: 'Plan' }, { label: 'Status' }, { label: 'Mulai' }, { label: 'Tagihan berikutnya' }, { label: 'Aksi', hidden: true }]}
        empty={search || status
          ? <EmptyState title="Tidak ada langganan yang cocok" description="Ubah kata kunci pencarian atau filter status." />
          : <EmptyState icon={Repeat} title="Belum ada langganan" action={<TextButton write onClick={() => setCreateOpen(true)}>Buat langganan pertama</TextButton>} />}
      >
        {subscriptions.map((subscription) => (
          <tr key={subscription.id} className={tableRow}>
            <td className={`${tableCell} font-medium text-ink`}>{customerName(subscription)}</td>
            <td className={`${tableCell} text-body`}>
              <p>{planName(subscription)}</p>
              {subscription.plan_price != null && (
                <p className="mt-1 text-[12px] text-muted">{formatCurrency(subscription.plan_price)}</p>
              )}
            </td>
            <td className={tableCell}>
              <div className="flex flex-wrap items-center gap-2">
                <StatusStamp tone={subscriptionStamp[subscription.status]?.tone ?? 'info'}>{subscriptionStamp[subscription.status]?.label ?? subscription.status}</StatusStamp>
                {subscription.pending_cancellation && (
                  <StatusStamp tone="waiting">Menunggu pembatalan</StatusStamp>
                )}
              </div>
              {subscription.status === 'pending' && subscription.checkout_status === 'expired' && (
                <p className="mt-2 text-xs font-medium text-body">Checkout kedaluwarsa. Pembayaran dapat dilanjutkan dari invoice atau portal.</p>
              )}
            </td>
            <td className={`${tableCell} text-body`}>{formatDate(subscription.start_date)}</td>
            <td className={`${tableCell} text-body`}>{formatDate(subscription.next_billing_date)}</td>
            <td className={tableCell}>
              <div className="flex items-center justify-end gap-3 whitespace-nowrap">
                <TextButton tone="ink" onClick={() => setDetailID(subscription.id)} aria-label={`Detail langganan ${subscription.customer_name ?? ''} ${subscription.plan_name ?? ''}`.trim()}>Detail</TextButton>
                {subscription.status === 'paused' && (
                  <TextButton write onClick={() => handleAction(subscription, 'resume')} disabled={actionID === subscription.id}>Lanjutkan</TextButton>
                )}
                {(subscription.status === 'active' || subscription.status === 'trial') && (
                  <TextButton write tone="warning" onClick={() => handleAction(subscription, 'pause')} disabled={actionID === subscription.id}>Jeda</TextButton>
                )}
                {(subscription.status === 'pending' || subscription.status === 'active' || subscription.status === 'trial' || subscription.status === 'paused')
                  && !(isSales && subscription.pending_cancellation) && (
                  <TextButton write tone="danger" onClick={() => handleAction(subscription, 'cancel')} disabled={actionID === subscription.id}>{cancelCopy.button}</TextButton>
                )}
                {actionID === subscription.id && <span className="text-muted">Memproses...</span>}
              </div>
            </td>
          </tr>
        ))}
      </DataTable>

      <Pagination page={page} totalPages={totalPages} total={total} noun="langganan" onPage={setPage} />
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
        title={statusConfirm.target?.action === 'cancel' ? cancelCopy.title : 'Jeda langganan?'}
        description={statusConfirm.target?.action === 'cancel'
          ? <>Langganan <strong className="text-ink">{statusConfirm.target?.subscription.customer_name}</strong>. {cancelCopy.description}</>
          : <>Langganan <strong className="text-ink">{statusConfirm.target?.subscription.customer_name}</strong> akan dijeda. Penagihan berhenti sampai langganan dilanjutkan.</>}
        confirmLabel={statusConfirm.target?.action === 'cancel' ? cancelCopy.confirm : 'Ya, jeda'}
        tone={statusConfirm.target?.action === 'cancel' && !isSales ? 'danger' : 'primary'}
        busy={statusConfirm.busy}
        error={statusConfirm.error}
      >
        <div className="mt-4">
          <Textarea label="Alasan" hint="(opsional)" value={reason} onChange={(event) => setReason(event.target.value)} maxLength={500} />
        </div>
      </ConfirmDialog>
    </div>
  )
}
