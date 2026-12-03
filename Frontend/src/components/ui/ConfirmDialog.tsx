import { useRef, type ReactNode } from 'react'
import Modal from './Modal'
import SubmitButton from './SubmitButton'

interface ConfirmDialogProps {
  open: boolean
  onClose: () => void
  onConfirm: () => void
  title: string
  description: ReactNode
  confirmLabel: string
  busy?: boolean
  error?: string | null
  /** danger (default) for destructive actions, primary for others. */
  tone?: 'danger' | 'primary'
  /** Label of the button that closes the dialog without acting. */
  cancelLabel?: string
  /** Extra content shown under the description, such as a reason field. */
  children?: ReactNode
  /** Keeps the confirm button disabled, e.g. until a consent box is ticked. */
  confirmDisabled?: boolean
}

export default function ConfirmDialog({ open, onClose, onConfirm, title, description, confirmLabel, busy = false, error, tone = 'danger', children, cancelLabel = 'Kembali', confirmDisabled = false }: ConfirmDialogProps) {
  const cancelRef = useRef<HTMLButtonElement>(null)
  return (
    <Modal open={open} onClose={() => { if (!busy) onClose() }} title={title} trapFocus initialFocusRef={cancelRef}>
      <div className="text-[14px] leading-6 text-body">{description}</div>
      {children}
      {error && <p role="alert" className="mt-4 text-[13px] text-void dark:text-red-300">{error}</p>}
      <div className="mt-6 flex flex-wrap justify-end gap-3">
        <button ref={cancelRef} type="button" disabled={busy} onClick={onClose} className="doc-line h-10 rounded-[8px] border px-4 text-[14px] font-semibold text-ink transition-colors hover:bg-canvas focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand disabled:opacity-50">{cancelLabel}</button>
        <SubmitButton type="button" disabled={busy || confirmDisabled} onClick={onConfirm} variant={tone === 'danger' ? 'danger' : 'primary'}>{busy ? 'Memproses...' : confirmLabel}</SubmitButton>
      </div>
    </Modal>
  )
}
