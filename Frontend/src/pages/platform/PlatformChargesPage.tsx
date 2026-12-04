import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import AdminTable, { Pager, cell, formatDate, row } from '../../components/platform/AdminTable'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import Select from '../../components/ui/Select'
import StatusStamp from '../../components/ui/StatusStamp'
import { useAuth } from '../../context/AuthContext'
import { usePagedList } from '../../hooks/usePagedList'
import { listAdminPlatformCharges, resolvePlatformCharge, type AdminCharge } from '../../lib/api'
import { formatCurrency } from '../../lib/format'
import { chargeStamp } from '../../lib/platformAdmin'

const statusOptions: Record<'autopay' | 'checkout', Array<[string, string]>> = {
  autopay: [['review_required', 'Perlu ditinjau'], ['pending', 'Diproses'], ['succeeded', 'Berhasil'], ['failed', 'Gagal']],
  checkout: [['active', 'Link aktif'], ['creating', 'Sedang dibuat'], ['completed', 'Berhasil'], ['expired', 'Kedaluwarsa'], ['failed', 'Gagal']],
}

/** Platform autopay charges and checkout sessions, with a way out for charges the worker could not verify. */
export default function PlatformChargesPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const [kind, setKind] = useState<'autopay' | 'checkout'>('autopay')
  const [status, setStatus] = useState('')
  const [resolving, setResolving] = useState<{ charge: AdminCharge; outcome: 'succeeded' | 'failed' } | null>(null)
  const list = usePagedList(
    token ? (page, signal) => listAdminPlatformCharges(token, { page, kind, status }, signal) : null,
    [token, kind, status],
    'Daftar pembayaran platform gagal dimuat.',
  )
  if (!token) return null

  return (
    <div>
      <DashboardPageHeader title="Autopay & checkout" description="Upaya pembayaran langganan PayLanggan: debit kartu otomatis dan link checkout." />

      <div className="mb-4 flex flex-wrap items-center gap-3">
        <div role="tablist" aria-label="Jenis pembayaran" className="glass inline-flex rounded-[10px] p-1">
          {(['autopay', 'checkout'] as const).map((value) => (
            <button key={value} type="button" role="tab" aria-selected={kind === value} onClick={() => { setKind(value); setStatus('') }}
              className={`rounded-[8px] px-4 py-1.5 text-[13px] font-semibold transition-colors ${kind === value ? 'bg-brand text-white' : 'text-body hover:text-ink'}`}>
              {value === 'autopay' ? 'Debit otomatis' : 'Checkout'}
            </button>
          ))}
        </div>
        <div className="w-full sm:w-[200px]">
          <Select label="Status" hideLabel value={status} onChange={(event) => setStatus(event.target.value)}>
            <option value="">Semua status</option>
            {statusOptions[kind].map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </Select>
        </div>
      </div>

      {list.error && <p role="alert" className="mb-4 text-[13px] text-red-600">{list.error}</p>}

      <AdminTable
        loading={list.loading}
        rowCount={list.items.length}
        empty={status ? 'Tidak ada data dengan status ini.' : kind === 'autopay' ? 'Belum ada debit otomatis.' : 'Belum ada checkout.'}
        minWidth={960}
        columns={[{ label: 'Bisnis' }, { label: 'Periode tagihan' }, { label: 'Dibuat' }, { label: 'Status' }, { label: 'Keterangan' }, { label: 'Jumlah', align: 'right' }, { label: '' }]}
      >
        {list.items.map((charge) => {
          const stamp = chargeStamp(charge.status)
          return (
            <tr key={charge.id} className={row}>
              <td className={cell}>
                <Link to={`/dashboard/platform/bisnis/${charge.business_id}`} className="font-semibold text-ink hover:text-brand hover:underline">{charge.business_name}</Link>
                <p className="mt-0.5 max-w-[220px] truncate font-mono text-[11px] text-body" title={charge.reference_id}>{charge.reference_id}</p>
              </td>
              <td className={`${cell} text-body`}>{formatDate(charge.period_start)}</td>
              <td className={`${cell} text-body`}>{formatDate(charge.created_at, true)}</td>
              <td className={cell}><StatusStamp tone={stamp.tone}>{stamp.label}</StatusStamp></td>
              <td className={`${cell} max-w-[240px] text-body`}><span className="line-clamp-2">{charge.failure_code ?? '—'}</span></td>
              <td className={`${cell} tabular text-right font-semibold text-ink`}>{formatCurrency(charge.amount)}</td>
              <td className={`${cell} text-right`}>
                {charge.kind === 'autopay' && charge.status === 'review_required' && (
                  <div className="flex justify-end gap-3 whitespace-nowrap">
                    <button type="button" onClick={() => setResolving({ charge, outcome: 'succeeded' })} className="text-[13px] font-semibold text-brand hover:underline dark:text-blue-300">Tandai berhasil</button>
                    <button type="button" onClick={() => setResolving({ charge, outcome: 'failed' })} className="text-[13px] font-semibold text-void hover:underline dark:text-red-300">Tandai gagal</button>
                  </div>
                )}
              </td>
            </tr>
          )
        })}
      </AdminTable>
      <Pager page={list.page} totalPages={list.totalPages} total={list.total} noun="data" onPage={list.setPage} />

      <ResolveDialog token={token} target={resolving} onClose={() => setResolving(null)} onDone={() => { setResolving(null); list.reload() }} />
    </div>
  )
}

function ResolveDialog({ token, target, onClose, onDone }: { token: string; target: { charge: AdminCharge; outcome: 'succeeded' | 'failed' } | null; onClose: () => void; onDone: () => void }) {
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => { if (target) { setNote(''); setError(null) } }, [target])
  const success = target?.outcome === 'succeeded'
  async function confirm() {
    if (!target) return
    setBusy(true)
    setError(null)
    try {
      await resolvePlatformCharge(token, target.charge.id, target.outcome, note.trim())
      onDone()
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Charge belum dapat ditinjau.')
    } finally {
      setBusy(false)
    }
  }
  return (
    <ConfirmDialog
      open={target !== null}
      onClose={() => { if (!busy) onClose() }}
      onConfirm={() => void confirm()}
      tone={success ? 'primary' : 'danger'}
      title={success ? 'Tandai debit otomatis berhasil?' : 'Tandai debit otomatis gagal?'}
      confirmLabel={success ? 'Tandai berhasil' : 'Tandai gagal'}
      busy={busy}
      error={error}
      description={target ? (success
        ? <>Pastikan dana <strong>{formatCurrency(target.charge.amount)}</strong> dari <strong>{target.charge.business_name}</strong> sudah masuk di dashboard Xendit. Tagihannya akan lunas dan langganannya aktif sampai akhir periode.</>
        : <>Debit untuk <strong>{target.charge.business_name}</strong> ditutup sebagai gagal dan tidak dicoba ulang. Bisnis perlu membayar tagihan ini lewat checkout.</>) : ''}
    >
      <label className="mt-4 block text-[13px] font-medium text-body">
        Catatan (opsional)
        <textarea value={note} onChange={(event) => setNote(event.target.value)} maxLength={500} rows={2} placeholder="Contoh: dicek di dashboard Xendit, status PAID" className="doc-field mt-1.5 block w-full rounded-[8px] border px-3 py-2 text-[14px] text-ink placeholder:text-muted" />
      </label>
    </ConfirmDialog>
  )
}
