import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Plus, X } from 'lucide-react'
import Modal from '../../../components/ui/Modal'
import Input from '../../../components/ui/Input'
import Select from '../../../components/ui/Select'
import SubmitButton from '../../../components/ui/SubmitButton'
import { useAuth } from '../../../context/AuthContext'
import { createAddOn, createPlan, createProduct, createService, type AddOnAttachmentKind, type Service } from '../../../lib/api'
import {
  attachmentLabels,
  draftAddOnsWithoutPlan,
  emptyAddOnDraft,
  emptyPlanDraft,
  emptyProductDraft,
  hasDraftErrors,
  runQuickCreate,
  validateProductDraft,
  type AddOnDraft,
  type DraftErrors,
  type PlanDraft,
  type ProductDraft,
  type QuickCreateResult,
} from '../../../lib/catalog'
import { billingCycleLabel } from '../../../lib/format'
import ErrorMessage from '../../../components/ui/ErrorMessage'

const NEW_SERVICE = '__new'
const field = 'doc-field w-full rounded-[8px] border px-3 py-2 text-[14px] text-ink placeholder:text-muted'
const removeButton =
  'flex h-9 w-9 shrink-0 items-center justify-center rounded-[8px] text-muted transition-colors hover:bg-canvas hover:text-ink focus-visible:outline-2 focus-visible:outline-brand'

interface QuickCreateModalProps {
  open: boolean
  onClose: () => void
  services: Service[]
  defaultServiceId: string
  /** Called after the product exists; the page reloads and opens it. */
  onCreated: (result: QuickCreateResult) => Promise<void>
  /** Called when a new service was saved but the product was not, so the list can show it. */
  onServicesChanged: () => Promise<void>
}

function CycleSelect({ id, value, onChange, cycles }: { id: string; value: string; onChange: (value: string) => void; cycles: string[] }) {
  return (
    <Select id={id} label="Siklus tagihan" hideLabel value={value} onChange={(event) => onChange(event.target.value)}>
      {cycles.map((cycle) => (
        <option key={cycle} value={cycle}>
          {billingCycleLabel[cycle]}
        </option>
      ))}
    </Select>
  )
}

/**
 * One form for everything a sellable product needs: its service, the product,
 * its plans and (optionally) add-ons. Replaces creating each on its own tab.
 */
export default function QuickCreateModal({ open, onClose, services, defaultServiceId, onCreated, onServicesChanged }: QuickCreateModalProps) {
  const { auth } = useAuth()
  const [draft, setDraft] = useState<ProductDraft>(() => emptyProductDraft())
  // Errors show after the first save attempt, then follow each edit.
  const [attempted, setAttempted] = useState(false)
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState<string | null>(null)
  const createdServiceId = useRef<string | null>(null)

  useEffect(() => {
    if (!open) return
    const initial = services.some((service) => service.id === defaultServiceId) ? defaultServiceId : (services[0]?.id ?? '')
    setDraft(emptyProductDraft(initial))
    setAttempted(false)
    setSaveError(null)
    createdServiceId.current = null
    // Only when the form opens: later service list reloads must not wipe what was typed.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open])

  const update = (patch: Partial<ProductDraft>) => setDraft((current) => ({ ...current, ...patch }))
  const updatePlan = (index: number, patch: Partial<PlanDraft>) =>
    setDraft((current) => ({ ...current, plans: current.plans.map((plan, i) => (i === index ? { ...plan, ...patch } : plan)) }))
  const updateAddOn = (index: number, patch: Partial<AddOnDraft>) =>
    setDraft((current) => ({ ...current, addOns: current.addOns.map((addOn, i) => (i === index ? { ...addOn, ...patch } : addOn)) }))

  function addPlan() {
    // Offer the cycle not used yet: after "Bulanan" usually comes "Tahunan".
    const used = new Set(draft.plans.map((plan) => plan.billing_cycle))
    const next = ['monthly', 'yearly', 'weekly', 'daily'].find((cycle) => !used.has(cycle)) ?? 'monthly'
    update({ plans: [...draft.plans, emptyPlanDraft(next)] })
  }

  const creatingService = draft.serviceId === '' || services.length === 0
  const orphanAddOns = new Set(draftAddOnsWithoutPlan(draft))
  const errors: DraftErrors = attempted ? validateProductDraft(draft) : { plans: {}, addOns: {} }

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (!auth || saving) return
    const found = validateProductDraft(draft)
    setAttempted(true)
    setSaveError(null)
    if (hasDraftErrors(found)) return

    const token = auth.token
    setSaving(true)
    try {
      const result = await runQuickCreate(draft, {
        createService: async (payload) => {
          const service = await createService(token, payload)
          createdServiceId.current = service.id
          return service
        },
        createProduct: (payload) => createProduct(token, payload),
        createPlan: (payload) => createPlan(token, payload),
        createAddOn: (payload) => createAddOn(token, payload),
      })
      await onCreated(result)
      onClose()
    } catch (err) {
      setSaveError(err instanceof Error && err.message ? err.message : 'Produk belum tersimpan. Coba lagi.')
      // The new service was saved before the product failed: reuse it on retry.
      if (createdServiceId.current) {
        const id = createdServiceId.current
        createdServiceId.current = null
        await onServicesChanged()
        update({ serviceId: id, newServiceName: '' })
      }
    } finally {
      setSaving(false)
    }
  }

  return (
    <Modal open={open} onClose={saving ? () => {} : onClose} title="Buat produk" size="wide" trapFocus>
      <form onSubmit={handleSubmit} noValidate className="space-y-6">
        <fieldset className="space-y-4">
          <legend className="sr-only">Produk</legend>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              {services.length > 0 ? (
                <Select
                  id="quick_service"
                  label="Layanan"
                  value={draft.serviceId || NEW_SERVICE}
                  onChange={(event) => update({ serviceId: event.target.value === NEW_SERVICE ? '' : event.target.value })}
                >
                  {services.map((service) => (
                    <option key={service.id} value={service.id}>
                      {service.name}
                    </option>
                  ))}
                  <option value={NEW_SERVICE}>+ Layanan baru</option>
                </Select>
              ) : null}
              {creatingService && (
                <div className={services.length > 0 ? 'mt-2' : ''}>
                  <Input
                    id="quick_new_service"
                    label={services.length > 0 ? 'Nama layanan baru' : 'Layanan'}
                    placeholder="Misalnya Software kasir"
                    value={draft.newServiceName}
                    onChange={(event) => update({ newServiceName: event.target.value })}
                    aria-invalid={Boolean(errors.service)}
                  />
                </div>
              )}
              {errors.service ? (
                <p className="mt-1.5 text-[12px] text-red-600 dark:text-red-300">{errors.service}</p>
              ) : (
                <p className="mt-1.5 text-[12px] text-muted">Kelompok untuk produk sejenis.</p>
              )}
            </div>
            <div>
              <Input
                id="quick_product_name"
                label="Nama produk"
                placeholder="Misalnya Kasirku Pro"
                value={draft.name}
                onChange={(event) => update({ name: event.target.value })}
                aria-invalid={Boolean(errors.name)}
              />
              <ErrorMessage message={errors.name} className="mt-1.5" />
            </div>
          </div>
          <Input
            id="quick_product_description"
            label="Deskripsi (opsional)"
            value={draft.description}
            onChange={(event) => update({ description: event.target.value })}
          />
        </fieldset>

        <fieldset>
          <legend className="text-[14px] font-semibold text-ink">Plan</legend>
          <p className="mt-0.5 text-[12px] text-muted">Pilihan harga yang bisa dilanggan. Minimal satu.</p>
          <div className="mt-3 hidden grid-cols-[minmax(0,1fr)_140px_130px_90px_36px] gap-2 text-[12px] font-medium text-body sm:grid">
            <span>Nama</span>
            <span>Harga (Rp)</span>
            <span>Siklus</span>
            <span>Trial (hari)</span>
          </div>
          <div className="mt-2 space-y-3 sm:space-y-2">
            {draft.plans.map((plan, index) => (
              <div key={index}>
                <div className="grid grid-cols-2 items-end gap-2 sm:grid-cols-[minmax(0,1fr)_140px_130px_90px_36px] sm:items-start">
                  <input
                    aria-label={`Nama plan ${index + 1}`}
                    className={`${field} col-span-2 sm:col-span-1`}
                    placeholder="Bulanan"
                    value={plan.name}
                    onChange={(event) => updatePlan(index, { name: event.target.value })}
                  />
                  <label className="block sm:contents">
                    <span className="mb-1 block text-[12px] text-body sm:hidden">Harga (Rp)</span>
                    <input
                      aria-label={`Harga plan ${index + 1} dalam rupiah`}
                      className={field}
                      inputMode="numeric"
                      placeholder="499000"
                      value={plan.price}
                      onChange={(event) => updatePlan(index, { price: event.target.value })}
                    />
                  </label>
                  <CycleSelect
                    id={`quick_plan_cycle_${index}`}
                    value={plan.billing_cycle}
                    onChange={(value) => updatePlan(index, { billing_cycle: value })}
                    cycles={['monthly', 'yearly', 'weekly', 'daily']}
                  />
                  <label className="block sm:contents">
                    <span className="mb-1 block text-[12px] text-body sm:hidden">Trial (hari)</span>
                    <input
                      aria-label={`Masa trial plan ${index + 1} dalam hari`}
                      className={field}
                      inputMode="numeric"
                      value={plan.trial_days}
                      onChange={(event) => updatePlan(index, { trial_days: event.target.value })}
                    />
                  </label>
                  <button
                    type="button"
                    className={removeButton}
                    onClick={() => update({ plans: draft.plans.filter((_, i) => i !== index) })}
                    disabled={draft.plans.length === 1}
                    aria-label={`Hapus baris plan ${index + 1}`}
                  >
                    <X size={16} />
                  </button>
                </div>
                {errors.plans[index] && <p className="mt-1 text-[12px] text-red-600 dark:text-red-300">{errors.plans[index]}</p>}
              </div>
            ))}
          </div>
          <button type="button" onClick={addPlan} className="mt-3 inline-flex items-center gap-1 text-[13px] font-semibold text-brand hover:underline dark:text-indigo-300">
            <Plus size={15} aria-hidden="true" />
            Tambah plan
          </button>
        </fieldset>

        <fieldset>
          <legend className="text-[14px] font-semibold text-ink">Add-on (opsional)</legend>
          <p className="mt-0.5 text-[12px] text-muted">Tambahan berbayar dari layanan ini, bisa dipakai juga di produk lain. Wajib berarti selalu ikut tertagih.</p>
          {draft.addOns.length > 0 && (
            <>
              <div className="mt-3 hidden grid-cols-[minmax(0,1fr)_120px_120px_120px_96px_36px] gap-2 text-[12px] font-medium text-body sm:grid">
                <span>Nama</span>
                <span>Harga (Rp)</span>
                <span>Siklus</span>
                <span>Jenis</span>
                <span>Di checkout</span>
              </div>
              <div className="mt-2 space-y-3 sm:space-y-2">
                {draft.addOns.map((addOn, index) => (
                  <div key={index}>
                    <div className="grid grid-cols-2 items-end gap-2 sm:grid-cols-[minmax(0,1fr)_120px_120px_120px_96px_36px] sm:items-center">
                      <input
                        aria-label={`Nama add-on ${index + 1}`}
                        className={`${field} col-span-2 sm:col-span-1`}
                        placeholder="Outlet tambahan"
                        value={addOn.name}
                        onChange={(event) => updateAddOn(index, { name: event.target.value })}
                      />
                      <label className="block sm:contents">
                        <span className="mb-1 block text-[12px] text-body sm:hidden">Harga (Rp)</span>
                        <input
                          aria-label={`Harga add-on ${index + 1} dalam rupiah`}
                          className={field}
                          inputMode="numeric"
                          placeholder="150000"
                          value={addOn.price}
                          onChange={(event) => updateAddOn(index, { price: event.target.value })}
                        />
                      </label>
                      <CycleSelect
                        id={`quick_addon_cycle_${index}`}
                        value={addOn.billing_cycle}
                        onChange={(value) => updateAddOn(index, { billing_cycle: value })}
                        cycles={['monthly', 'yearly']}
                      />
                      <Select
                        id={`quick_addon_attachment_${index}`}
                        label={`Jenis add-on ${index + 1}`}
                        hideLabel
                        value={addOn.attachment}
                        onChange={(event) => updateAddOn(index, { attachment: event.target.value as AddOnAttachmentKind })}
                      >
                        {(Object.keys(attachmentLabels) as AddOnAttachmentKind[]).map((kind) => (
                          <option key={kind} value={kind}>
                            {attachmentLabels[kind]}
                          </option>
                        ))}
                      </Select>
                      <label className="flex items-center gap-2 text-[13px] text-ink">
                        <input
                          type="checkbox"
                          checked={addOn.visible_in_checkout}
                          onChange={(event) => updateAddOn(index, { visible_in_checkout: event.target.checked })}
                          className="size-4 accent-brand"
                        />
                        Tampilkan
                      </label>
                      <button
                        type="button"
                        className={removeButton}
                        onClick={() => update({ addOns: draft.addOns.filter((_, i) => i !== index) })}
                        aria-label={`Hapus baris add-on ${index + 1}`}
                      >
                        <X size={16} />
                      </button>
                    </div>
                    {errors.addOns[index] ? (
                      <p className="mt-1 text-[12px] text-red-600 dark:text-red-300">{errors.addOns[index]}</p>
                    ) : (
                      orphanAddOns.has(index) && (
                        <p className="mt-1 text-[12px] text-amber-700 dark:text-amber-300">
                          Belum ada plan {(billingCycleLabel[addOn.billing_cycle] ?? '').toLowerCase()}, jadi add-on ini belum bisa dipilih pelanggan.
                        </p>
                      )
                    )}
                  </div>
                ))}
              </div>
            </>
          )}
          <button
            type="button"
            onClick={() => update({ addOns: [...draft.addOns, emptyAddOnDraft()] })}
            className="mt-3 inline-flex items-center gap-1 text-[13px] font-semibold text-brand hover:underline dark:text-indigo-300"
          >
            <Plus size={15} aria-hidden="true" />
            Tambah add-on
          </button>
        </fieldset>

        {(errors.form || saveError) && (
          <p role="alert" className="text-[13px] text-red-600 dark:text-red-300">
            {saveError ?? errors.form}
          </p>
        )}

        <div className="flex flex-col-reverse gap-2 border-t border-border pt-4 sm:flex-row sm:justify-end">
          <SubmitButton type="button" variant="secondary" onClick={onClose} disabled={saving}>
            Batal
          </SubmitButton>
          <SubmitButton type="submit" disabled={saving}>
            {saving ? 'Menyimpan...' : 'Simpan produk'}
          </SubmitButton>
        </div>
      </form>
    </Modal>
  )
}
