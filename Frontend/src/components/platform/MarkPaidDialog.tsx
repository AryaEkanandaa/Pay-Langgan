import { useEffect, useState } from 'react'
import ConfirmDialog from '../ui/ConfirmDialog'
import { markPlatformInvoicePaid, type AdminPlatformInvoice } from '../../lib/api'
import { formatCurrency } from '../../lib/format'
import { periodLabel } from '../../lib/platformAdmin'

interface MarkPaidDialogProps {
  token: string
  invoice: AdminPlatformInvoice | null
  onClose: () => void
  onDone: (invoice: AdminPlatformInvoice) => void
}

/** Settles a platform invoice paid outside Xendit, e.g. by bank transfer. */
export default function MarkPaidDialog({ token, invoice, onClose, onDone }: MarkPaidDialogProps) {
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (invoice) {
      setNote('')
      setError(null)
    }
  }, [invoice])

  async function confirm() {
    if (!invoice) return
    setBusy(true)
    setError(null)
    try {
      onDone(await markPlatformInvoicePaid(token, invoice.id, note.trim()))
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Tagihan belum dapat ditandai lunas.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <ConfirmDialog
      open={invoice !== null}
      onClose={() => { if (!busy) onClose() }}
      onConfirm={() => void confirm()}
      tone="primary"
      title="Tandai tagihan lunas"
      confirmLabel="Tandai lunas"
      busy={busy}
      error={error}
      description={invoice ? (
        <>
          Tagihan <strong>{formatCurrency(invoice.amount)}</strong> milik <strong>{invoice.business_name}</strong> untuk periode {periodLabel(invoice.period_start, invoice.period_end)} akan ditandai lunas, dan langganannya aktif sampai akhir periode. Link checkout yang masih terbuka untuk tagihan ini akan ditutup.
        </>
      ) : ''}
    >
      <label className="mt-4 block text-[13px] font-medium text-body">
        Catatan (opsional)
        <textarea
          value={note}
          onChange={(event) => setNote(event.target.value)}
          maxLength={500}
          rows={2}
          placeholder="Contoh: transfer BCA 4 Des, ref 123456"
          className="doc-field mt-1.5 block w-full rounded-[8px] border px-3 py-2 text-[14px] text-ink placeholder:text-muted"
        />
      </label>
    </ConfirmDialog>
  )
}
