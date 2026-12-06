import { useCallback, useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react'
import { Minus, Plus } from 'lucide-react'
import Modal from '../ui/Modal'
import SearchPicker from '../ui/SearchPicker'
import SubmitButton from '../ui/SubmitButton'
import {
  ApiError,
  createSubscription,
  listAddOns,
  listCustomers,
  listPlans,
  previewSubscription,
  type AddOn,
  type Customer,
  type Plan,
  type SubscriptionDetail,
  type SubscriptionPreview,
} from '../../lib/api'
import { addOnsForPlan, attachmentLabels, isSellable } from '../../lib/catalog'
import { formatCurrency } from '../../lib/format'
import { discountDurationText } from '../../lib/couponDuration'
import StatusStamp from '../ui/StatusStamp'
import ErrorMessage from '../ui/ErrorMessage'

interface Props {
  open: boolean
  token: string
  onClose: () => void
  onCreated: (subscription: SubscriptionDetail) => void
}

const periodWord: Record<string, string> = { monthly: 'bulan', yearly: 'tahun', weekly: 'minggu', daily: 'hari' }

/** One numbered step of the form: the content is a real sequence. */
function Step({ number, title, children }: { number: number; title: string; children: ReactNode }) {
  return (
    <section className="grid grid-cols-[28px_1fr] gap-x-3 sm:grid-cols-[28px_120px_1fr]">
      <span aria-hidden="true" className="tabular mt-2.5 text-[13px] font-bold text-muted">{number}</span>
      <h3 className="mt-2.5 text-[14px] font-semibold text-ink">{title}</h3>
      <div className="col-span-2 mt-2 sm:col-span-1 sm:mt-0">{children}</div>
    </section>
  )
}

/** Creates a subscription for an existing customer, with the price worked out before saving. */
export default function CreateSubscriptionModal({ open, token, onClose, onCreated }: Props) {
  const [customer, setCustomer] = useState<Customer | null>(null)
  const [plan, setPlan] = useState<Plan | null>(null)
  const [addOns, setAddOns] = useState<AddOn[]>([])
  const [quantities, setQuantities] = useState<Record<string, number>>({})
  const [couponCode, setCouponCode] = useState('')
  const [preview, setPreview] = useState<SubscriptionPreview | null>(null)
  const [previewError, setPreviewError] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!open) return
    setCustomer(null); setPlan(null); setQuantities({}); setCouponCode(''); setPreview(null); setPreviewError(null); setError(null)
    listAddOns(token, { limit: 100 }).then((result) => setAddOns(result.items)).catch(() => setAddOns([]))
  }, [open, token])

  const searchCustomers = useCallback(async (query: string) => (await listCustomers(token, { limit: 8, search: query || undefined })).items, [token])
  // Archived plans keep their subscriptions but cannot start new ones; plans
  // waiting for (or refused) admin approval cannot be used at all.
  const searchPlans = useCallback(async (query: string) => (await listPlans(token, { limit: 20, search: query || undefined })).items.filter(isSellable).slice(0, 8), [token])

  // Add-ons attached to the plan's product; mandatory ones are always included (at least 1).
  const availableAddOns = useMemo(() => addOnsForPlan(addOns, plan), [addOns, plan])
  const quantityOf = useCallback(
    (addOn: AddOn, mandatory: boolean) => Math.max(mandatory ? 1 : 0, quantities[addOn.id] ?? 0),
    [quantities],
  )
  const selectedAddOns = useMemo(
    () =>
      availableAddOns
        .map(({ addOn, attachment }) => ({ add_on_id: addOn.id, quantity: quantityOf(addOn, attachment === 'mandatory') }))
        .filter((item) => item.quantity > 0),
    [availableAddOns, quantityOf],
  )
  const coupon = couponCode.trim()
  const period = plan ? periodWord[plan.billing_cycle] ?? plan.billing_cycle : 'periode'

  useEffect(() => {
    if (!open || !plan) { setPreview(null); setPreviewError(null); return }
    const controller = new AbortController()
    const timer = window.setTimeout(() => {
      previewSubscription(token, { plan_id: plan.id, add_ons: selectedAddOns, coupon_code: coupon || undefined }, controller.signal)
        .then((result) => { setPreview(result); setPreviewError(null) })
        .catch((err: unknown) => {
          if (controller.signal.aborted) return
          setPreview(null)
          setPreviewError(err instanceof ApiError ? err.message : 'Total belum bisa dihitung.')
        })
    }, 300)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [open, token, plan, selectedAddOns, coupon])

  function changeQuantity(addOn: AddOn, delta: number, mandatory = false) {
    setQuantities((current) => { const min = mandatory ? 1 : 0; return { ...current, [addOn.id]: Math.max(min, Math.min(99, Math.max(min, current[addOn.id] ?? 0) + delta)) } })
  }

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (!customer || !plan) { setError('Pilih pelanggan dan plan terlebih dahulu.'); return }
    setSaving(true)
    setError(null)
    try {
      onCreated(await createSubscription(token, { customer_id: customer.id, plan_id: plan.id, add_ons: selectedAddOns, coupon_code: coupon || undefined }))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Langganan belum tersimpan. Coba lagi.')
    } finally {
      setSaving(false)
    }
  }

  const discount = preview?.items.find((item) => item.type === 'discount')

  return (
    <Modal open={open} onClose={() => { if (!saving) onClose() }} title="Langganan baru" size="wide" trapFocus>
      <form onSubmit={handleSubmit}>
        <div className="space-y-5">
          <Step number={1} title="Pelanggan">
            <SearchPicker
              id="new_subscription_customer"
              label="Pelanggan"
              placeholder="Ketik nama atau email"
              selected={customer}
              onSelect={setCustomer}
              search={searchCustomers}
              toItem={(item) => ({ key: item.id, primary: item.name, secondary: item.email ?? undefined })}
              emptyText="Tidak ada pelanggan dengan nama atau email itu."
            />
          </Step>

          <Step number={2} title="Plan">
            <SearchPicker
              id="new_subscription_plan"
              label="Plan"
              placeholder="Ketik nama plan"
              selected={plan}
              onSelect={(item) => { setPlan(item); setQuantities({}) }}
              search={searchPlans}
              toItem={(item) => ({ key: item.id, primary: item.name, secondary: `${formatCurrency(item.price)} per ${periodWord[item.billing_cycle] ?? item.billing_cycle}${item.trial_days > 0 ? `, trial ${item.trial_days} hari` : ''}` })}
              emptyText="Tidak ada plan dengan nama itu."
            />
          </Step>

          <Step number={3} title="Tambahan">
            {!plan ? (
              <p className="pt-2.5 text-[13px] text-body">Pilih plan dulu untuk melihat add-on yang tersedia.</p>
            ) : (
              <div className="space-y-3">
                {availableAddOns.length === 0 ? (
                  <p className="pt-2.5 text-[13px] text-body">Produk plan ini tidak punya add-on.</p>
                ) : (
                  <ul className="doc-line divide-y divide-[var(--color-line)] rounded-[8px] border">
                    {availableAddOns.map(({ addOn, attachment }) => {
                      const mandatory = attachment === 'mandatory'
                      const quantity = quantityOf(addOn, mandatory)
                      return (
                        <li key={addOn.id} className="flex items-center justify-between gap-3 px-3.5 py-2.5">
                          <span className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[14px] text-ink">
                            {addOn.name} <span className="tabular text-body">{formatCurrency(addOn.price)}</span>
                            {attachment !== 'optional' && <StatusStamp tone={mandatory ? 'info' : 'paid'}>{attachmentLabels[attachment]}</StatusStamp>}
                          </span>
                          <span className="flex items-center gap-1">
                            <button type="button" onClick={() => changeQuantity(addOn, -1, mandatory)} disabled={quantity <= (mandatory ? 1 : 0)} aria-label={`Kurangi ${addOn.name}`} className="doc-line flex h-8 w-8 items-center justify-center rounded-[6px] border text-ink hover:bg-canvas disabled:opacity-40"><Minus size={14} /></button>
                            <output aria-label={`Jumlah ${addOn.name}`} className="tabular w-8 text-center text-[14px] font-semibold text-ink">{quantity}</output>
                            <button type="button" onClick={() => changeQuantity(addOn, 1, mandatory)} aria-label={`Tambah ${addOn.name}`} className="doc-line flex h-8 w-8 items-center justify-center rounded-[6px] border text-ink hover:bg-canvas"><Plus size={14} /></button>
                          </span>
                        </li>
                      )
                    })}
                  </ul>
                )}
                <div className="flex flex-wrap items-center gap-3">
                  <label htmlFor="new_subscription_coupon" className="text-[13px] text-body">Kode kupon</label>
                  <input id="new_subscription_coupon" value={couponCode} onChange={(event) => setCouponCode(event.target.value.toUpperCase())} placeholder="Opsional" className="doc-field w-40 rounded-[8px] px-3 py-2 text-[14px] placeholder:normal-case placeholder:text-muted" />
                  {coupon && discount && <span className="tabular text-[13px] font-semibold text-paid">Hemat {formatCurrency(-discount.subtotal)}</span>}
                  {coupon && discount?.discount_duration && <span className="text-[13px] text-body">{discountDurationText(discount.discount_duration, discount.discount_cycles)}</span>}
                  {coupon && previewError && <span role="alert" className="text-[13px] text-void">{previewError}</span>}
                </div>
              </div>
            )}
          </Step>
        </div>

        <div className="doc-line mt-6 border-t pt-4">
          <div className="flex items-baseline justify-between gap-4">
            <span className="text-[14px] text-body">Total per {period}</span>
            <span className="tabular text-[22px] font-bold text-ink">{preview ? formatCurrency(preview.total_amount) : formatCurrency(0)}</span>
          </div>
          <p className="mt-1 text-[13px] text-body">
            {plan && plan.trial_days > 0
              ? `Pelanggan mulai dengan trial ${plan.trial_days} hari. Tagihan pertama terbit setelah trial berakhir.`
              : 'Invoice pertama terbit saat langganan disimpan.'}
          </p>
          <ErrorMessage message={error} className="mt-3" />
          <div className="mt-5 flex justify-end gap-3">
            <SubmitButton type="button" variant="secondary" onClick={onClose} disabled={saving}>Kembali</SubmitButton>
            <SubmitButton type="submit" disabled={saving || !customer || !plan || Boolean(previewError)}>{saving ? 'Menyimpan…' : 'Buat langganan'}</SubmitButton>
          </div>
        </div>
      </form>
    </Modal>
  )
}
