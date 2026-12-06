import { useEffect, useState, type FormEvent } from 'react'
import Modal from '../../../components/ui/Modal'
import Input from '../../../components/ui/Input'
import Select from '../../../components/ui/Select'
import SubmitButton from '../../../components/ui/SubmitButton'
import type { AddOn, AddOnAttachmentKind, Product } from '../../../lib/api'
import { priceError } from '../../../lib/money'
import { attachmentHints, attachmentLabels } from '../../../lib/catalog'
import ErrorMessage from '../../../components/ui/ErrorMessage'

export interface AddOnFormValues {
  visible_in_checkout: boolean
  name: string
  price: string
  billing_cycle: string
  attachment: AddOnAttachmentKind
}

interface AddOnFormModalProps {
  open: boolean
  onClose: () => void
  onSubmit: (values: AddOnFormValues) => Promise<void>
  addOn: AddOn | null
  /** The service that owns the add-on. */
  serviceName: string
  /** When creating from a product, the new add-on is attached to it right away. */
  product?: Product | null
}

export default function AddOnFormModal({ open, onClose, onSubmit, addOn, serviceName, product = null }: AddOnFormModalProps) {
  const [values, setValues] = useState<AddOnFormValues>({
    visible_in_checkout: true,
    name: '',
    price: '',
    billing_cycle: 'monthly',
    attachment: 'optional',
  })
  const [error, setError] = useState<string | null>(null)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const attachToProduct = !addOn && product

  useEffect(() => {
    if (open) {
      setValues({
        visible_in_checkout: addOn?.visible_in_checkout ?? true,
        name: addOn?.name ?? '',
        price: addOn ? String(addOn.price) : '',
        billing_cycle: addOn?.billing_cycle ?? 'monthly',
        attachment: 'optional',
      })
      setError(null)
    }
  }, [open, addOn])

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    const problem = priceError(values.price, addOn?.price)
    if (problem) {
      setError(problem)
      return
    }

    setIsSubmitting(true)
    try {
      await onSubmit(values)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Terjadi kesalahan, coba lagi.')
    } finally {
      setIsSubmitting(false)
    }
  }

  return (
    <Modal open={open} onClose={onClose} title={addOn ? 'Edit add-on' : 'Tambah add-on'}>
      <form onSubmit={handleSubmit} className="space-y-4">
        <p className="text-[13px] text-body">
          Add-on milik layanan <strong className="text-ink">{serviceName}</strong> dan bisa ditempel ke produk mana pun di layanan itu.
          {addOn && (addOn.attachments?.length ?? 0) > 1 && ` Perubahan berlaku di ${addOn.attachments.length} produk yang memakainya.`}
        </p>
        <Input
          id="addon_name"
          label="Nama add-on"
          required
          value={values.name}
          onChange={(event) => setValues((v) => ({ ...v, name: event.target.value }))}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <Input
            id="addon_price"
            label="Harga (Rp)"
            type="number"
            min="0"
            required
            value={values.price}
            onChange={(event) => setValues((v) => ({ ...v, price: event.target.value }))}
          />
          <Select
            id="addon_billing_cycle"
            label="Siklus tagihan"
            value={values.billing_cycle}
            onChange={(event) => setValues((v) => ({ ...v, billing_cycle: event.target.value }))}
          >
            <option value="monthly">Bulanan</option>
            <option value="yearly">Tahunan</option>
          </Select>
        </div>

        {attachToProduct && (
          <div>
            <Select
              id="addon_attachment"
              label={`Di produk ${product.name}`}
              value={values.attachment}
              onChange={(event) => setValues((v) => ({ ...v, attachment: event.target.value as AddOnAttachmentKind }))}
            >
              {(Object.keys(attachmentLabels) as AddOnAttachmentKind[]).map((kind) => (
                <option key={kind} value={kind}>
                  {attachmentLabels[kind]}
                </option>
              ))}
            </Select>
            <p className="mt-1.5 text-[12px] text-muted">{attachmentHints[values.attachment]}</p>
          </div>
        )}

        <label className="flex cursor-pointer items-start gap-3 rounded-[8px] border border-border p-3 text-[13px] text-ink">
          <input
            type="checkbox"
            checked={values.visible_in_checkout}
            onChange={(event) => setValues((v) => ({ ...v, visible_in_checkout: event.target.checked }))}
            className="mt-0.5 size-4 shrink-0 accent-brand focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand"
          />
          <span>
            <span className="font-medium">Tampilkan di checkout</span>
            <span className="mt-0.5 block text-body">
              Jika dimatikan, add-on hanya bisa ditambahkan oleh tim Anda. Add-on wajib tetap ikut tertagih.
            </span>
          </span>
        </label>

        <ErrorMessage message={error} />

        <SubmitButton type="submit" className="w-full" disabled={isSubmitting}>
          {isSubmitting ? 'Menyimpan...' : 'Simpan'}
        </SubmitButton>
      </form>
    </Modal>
  )
}
