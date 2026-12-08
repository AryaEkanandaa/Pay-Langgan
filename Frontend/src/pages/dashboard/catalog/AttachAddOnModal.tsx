import { useEffect, useState, type FormEvent } from 'react'
import { Plus } from 'lucide-react'
import Modal from '../../../components/ui/Modal'
import SubmitButton from '../../../components/ui/SubmitButton'
import type { AddOn, AddOnAttachmentKind, Product } from '../../../lib/api'
import { attachmentHints, attachmentLabels } from '../../../lib/catalog'
import { billingCycleLabel, formatCurrency } from '../../../lib/format'
import ErrorMessage from '../../../components/ui/ErrorMessage'
import WriteButton from '../../../components/ui/WriteButton'

interface AttachAddOnModalProps {
  open: boolean
  onClose: () => void
  product: Product
  serviceName: string
  /** Add-ons of the service not on this product yet. */
  choices: AddOn[]
  onAttach: (addOnId: string, attachment: AddOnAttachmentKind) => Promise<void>
  onCreateNew: () => void
}

const kinds = Object.keys(attachmentLabels) as AddOnAttachmentKind[]

const choiceClass = (checked: boolean) =>
  `flex cursor-pointer items-start gap-3 rounded-[8px] border px-3 py-2.5 transition-colors has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-brand ${
    checked ? 'border-brand bg-brand/5 dark:bg-brand/15' : 'border-border hover:bg-canvas'
  }`

/** "Tempel add-on": offer an existing add-on of the service on this product. */
export default function AttachAddOnModal({ open, onClose, product, serviceName, choices, onAttach, onCreateNew }: AttachAddOnModalProps) {
  const [addOnId, setAddOnId] = useState('')
  const [attachment, setAttachment] = useState<AddOnAttachmentKind>('optional')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open) return
    setAddOnId(choices[0]?.id ?? '')
    setAttachment('optional')
    setError(null)
    // Reset only when the dialog opens; choices change after saving.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open])

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!addOnId) return
    setBusy(true)
    setError(null)
    try {
      await onAttach(addOnId, attachment)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal menempel add-on.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal open={open} onClose={onClose} title="Tempel add-on" trapFocus>
      <form onSubmit={submit} className="space-y-5">
        <p className="text-[13px] text-body">
          Pilih add-on dari layanan <strong className="text-ink">{serviceName}</strong> untuk ditawarkan di produk{' '}
          <strong className="text-ink">{product.name}</strong>.
        </p>

        {choices.length === 0 ? (
          <p className="rounded-[8px] border border-dashed border-border px-4 py-5 text-center text-[13px] text-body">
            Semua add-on layanan ini sudah ada di produk ini.
          </p>
        ) : (
          <fieldset>
            <legend className="text-[13px] font-medium text-body">Add-on</legend>
            <div className="mt-1.5 max-h-[240px] space-y-1.5 overflow-y-auto pr-1">
              {choices.map((addOn) => (
                <label key={addOn.id} className={choiceClass(addOnId === addOn.id)}>
                  <input
                    type="radio"
                    name="attach_add_on"
                    value={addOn.id}
                    checked={addOnId === addOn.id}
                    onChange={() => setAddOnId(addOn.id)}
                    className="mt-0.5 size-4 shrink-0 accent-brand"
                  />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-[14px] font-medium text-ink">{addOn.name}</span>
                    <span className="block text-[12px] text-muted">
                      {formatCurrency(addOn.price)} · {billingCycleLabel[addOn.billing_cycle] ?? addOn.billing_cycle}
                      {addOn.attachments.length > 0 ? ` · dipakai ${addOn.attachments.length} produk lain` : ''}
                    </span>
                  </span>
                </label>
              ))}
            </div>
          </fieldset>
        )}

        {choices.length > 0 && (
          <fieldset>
            <legend className="text-[13px] font-medium text-body">Cara ditawarkan</legend>
            <div className="mt-1.5 space-y-1.5">
              {kinds.map((kind) => (
                <label key={kind} className={choiceClass(attachment === kind)}>
                  <input
                    type="radio"
                    name="attach_kind"
                    value={kind}
                    checked={attachment === kind}
                    onChange={() => setAttachment(kind)}
                    className="mt-0.5 size-4 shrink-0 accent-brand"
                  />
                  <span>
                    <span className="block text-[14px] font-medium text-ink">{attachmentLabels[kind]}</span>
                    <span className="block text-[12px] leading-snug text-muted">{attachmentHints[kind]}</span>
                  </span>
                </label>
              ))}
            </div>
          </fieldset>
        )}

        <ErrorMessage message={error} />

        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between">
          <WriteButton
            type="button"
            onClick={onCreateNew}
            className="inline-flex items-center gap-1.5 self-start text-[13px] font-semibold text-brand hover:underline focus-visible:outline-2 focus-visible:outline-brand dark:text-indigo-300"
          >
            <Plus size={14} aria-hidden="true" />
            Buat add-on baru
          </WriteButton>
          {choices.length > 0 && (
            <SubmitButton type="submit" disabled={busy || !addOnId}>
              {busy ? 'Menyimpan...' : 'Tempel'}
            </SubmitButton>
          )}
        </div>
      </form>
    </Modal>
  )
}
