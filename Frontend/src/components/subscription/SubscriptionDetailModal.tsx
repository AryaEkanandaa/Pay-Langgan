import { useCallback, useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react'
import Modal from '../ui/Modal'
import ConfirmDialog from '../ui/ConfirmDialog'
import Input from '../ui/Input'
import Select from '../ui/Select'
import StatusStamp from '../ui/StatusStamp'
import Tabs from '../ui/Tabs'
import { textButtonClass } from '../ui/buttonStyles'
import SubmitButton from '../ui/SubmitButton'
import { useConfirmAction } from '../../hooks/useConfirmAction'
import {
  ApiError,
  addSubscriptionAddOn,
  applySubscriptionCoupon,
  getAutopay,
  getSubscription,
  listAddOns,
  listPaymentMethods,
  listPayments,
  previewSubscription,
  removeSubscriptionAddOn,
  removeSubscriptionCoupon,
  setAutopay,
  type AddOn,
  type AutopaySettings,
  type PaymentHistoryItem,
  type PaymentMethodSummary,
  type SubscriptionDetail,
} from '../../lib/api'
import { formatCurrency, formatDate as formatDateText } from '../../lib/format'
import { remainingDiscountText } from '../../lib/couponDuration'
import { isSellable } from '../../lib/catalog'
import { providerLabel } from '../../lib/paymentLabels'
import { paymentStamp, subscriptionStamp } from '../../lib/statusStamps'
import ErrorMessage from '../ui/ErrorMessage'
import WriteButton from '../ui/WriteButton'

interface Props {
  subscriptionID: string | null
  token: string
  /** Admin and Sales can change add-ons and coupons. */
  canEdit: boolean
  /** Payment data and automatic debit are limited to Admin and Finance. */
  canManagePayments: boolean
  onClose: () => void
  onChanged: () => void
}

type Tab = 'summary' | 'extras' | 'payments'

const periodWord: Record<string, string> = { monthly: 'bulan', yearly: 'tahun', weekly: 'minggu', daily: 'hari' }

function formatDate(value: string | null | undefined) {
  return formatDateText(value)
}

function todayInput() {
  return new Date().toISOString().slice(0, 10)
}

function Row({ label, children, strong = false }: { label: string; children: ReactNode; strong?: boolean }) {
  return (
    <div className="doc-line flex items-baseline justify-between gap-6 border-b py-3 last:border-0">
      <dt className="text-[14px] text-body">{label}</dt>
      <dd className={`tabular text-right ${strong ? 'text-[16px] font-bold' : 'text-[14px] font-medium'} text-ink`}>{children}</dd>
    </div>
  )
}

const quietButton = textButtonClass('brand')
const removeButton = textButtonClass('danger')

export default function SubscriptionDetailModal({ subscriptionID, token, canEdit, canManagePayments, onClose, onChanged }: Props) {
  const [tab, setTab] = useState<Tab>('summary')
  const [detail, setDetail] = useState<SubscriptionDetail | null>(null)
  const [periodTotal, setPeriodTotal] = useState<number | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [addOns, setAddOns] = useState<AddOn[]>([])
  const [addOnID, setAddOnID] = useState('')
  const [quantity, setQuantity] = useState(1)
  const [couponCode, setCouponCode] = useState('')
  const [busy, setBusy] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [autopay, setAutopayState] = useState<AutopaySettings | null>(null)
  const [methods, setMethods] = useState<PaymentMethodSummary[]>([])
  const [payments, setPayments] = useState<PaymentHistoryItem[]>([])
  const [autopayForm, setAutopayForm] = useState({ payment_method_id: '', consent_reference: '', consented_at: todayInput(), consent_expires_at: '', max_amount: '' })
  const removeConfirm = useConfirmAction<{ kind: 'add_on' | 'coupon'; id: string; name: string }>()
  const autopayConfirm = useConfirmAction<'enable' | 'disable'>()

  const open = subscriptionID !== null

  // The amount of the next bill: plan, add-ons and coupon worked out by the server.
  const refreshTotal = useCallback(async (subscription: SubscriptionDetail) => {
    if (!subscription.plan) { setPeriodTotal(null); return }
    try {
      const result = await previewSubscription(token, {
        plan_id: subscription.plan.id,
        add_ons: (subscription.add_ons ?? []).map((item) => ({ add_on_id: item.add_on_id, quantity: item.quantity })),
        coupon_code: subscription.coupons?.[0]?.code,
      })
      setPeriodTotal(result.total_amount)
    } catch {
      setPeriodTotal(null)
    }
  }, [token])

  const loadPaymentData = useCallback(async (subscription: SubscriptionDetail) => {
    if (!canManagePayments) return
    const [settings, customerMethods, history] = await Promise.all([
      getAutopay(token, subscription.id),
      listPaymentMethods(token, subscription.customer_id),
      listPayments(token, { subscription_id: subscription.id, limit: 5 }),
    ])
    setAutopayState(settings)
    setMethods(customerMethods)
    setPayments(history.items)
    setAutopayForm((form) => ({ ...form, payment_method_id: customerMethods.find((method) => method.is_default)?.id ?? customerMethods[0]?.id ?? '' }))
  }, [token, canManagePayments])

  useEffect(() => {
    if (!subscriptionID) return
    let cancelled = false
    setTab('summary'); setDetail(null); setPeriodTotal(null); setLoadError(null); setActionError(null); setAutopayState(null); setMethods([]); setPayments([])
    getSubscription(token, subscriptionID)
      .then(async (result) => {
        if (cancelled) return
        setDetail(result)
        await Promise.all([refreshTotal(result), loadPaymentData(result).catch(() => undefined)])
      })
      .catch((err: unknown) => { if (!cancelled) setLoadError(err instanceof ApiError ? err.message : 'Detail langganan belum bisa dimuat.') })
    if (canEdit) listAddOns(token, { limit: 100 }).then((result) => { if (!cancelled) setAddOns(result.items) }).catch(() => undefined)
    return () => { cancelled = true }
  }, [subscriptionID, token, canEdit, loadPaymentData, refreshTotal])

  const availableAddOns = useMemo(() => {
    if (!detail?.plan) return []
    const attached = new Set((detail.add_ons ?? []).map((item) => item.add_on_id))
    return addOns.filter((addOn) => isSellable(addOn) && addOn.billing_cycle === detail.plan?.billing_cycle && addOn.attachments.some((link) => link.product_id === detail.product?.id) && !attached.has(addOn.id))
  }, [addOns, detail])

  const editable = canEdit && detail !== null && detail.status !== 'cancelled'
  const period = detail?.plan ? periodWord[detail.plan.billing_cycle] ?? detail.plan.billing_cycle : ''
  const stamp = detail ? subscriptionStamp[detail.status] ?? { tone: 'info' as const, label: detail.status } : null

  function applyChange(next: SubscriptionDetail) {
    setDetail(next)
    void refreshTotal(next)
    onChanged()
  }

  async function change(label: string, action: () => Promise<SubscriptionDetail>) {
    setBusy(label)
    setActionError(null)
    try {
      applyChange(await action())
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'Perubahan belum tersimpan. Coba lagi.')
    } finally {
      setBusy(null)
    }
  }

  function submitAddOn(event: FormEvent) {
    event.preventDefault()
    if (!detail || !addOnID) return
    void change('add-on', async () => {
      const result = await addSubscriptionAddOn(token, detail.id, { add_on_id: addOnID, quantity })
      setAddOnID(''); setQuantity(1)
      return result
    })
  }

  function submitCoupon(event: FormEvent) {
    event.preventDefault()
    if (!detail || !couponCode.trim()) return
    void change('coupon', async () => {
      const result = await applySubscriptionCoupon(token, detail.id, couponCode.trim())
      setCouponCode('')
      return result
    })
  }

  async function confirmRemove() {
    await removeConfirm.run(async (item) => {
      if (!detail) return
      applyChange(item.kind === 'add_on'
        ? await removeSubscriptionAddOn(token, detail.id, item.id)
        : await removeSubscriptionCoupon(token, detail.id, item.id))
    }, 'Item belum terhapus. Coba lagi.')
  }

  async function confirmAutopay() {
    await autopayConfirm.run(async (mode) => {
      if (!detail) return
      if (mode === 'disable') {
        setAutopayState(await setAutopay(token, detail.id, { enabled: false }))
        return
      }
      setAutopayState(await setAutopay(token, detail.id, {
        enabled: true,
        payment_method_id: autopayForm.payment_method_id,
        consent_reference: autopayForm.consent_reference.trim(),
        consented_at: new Date(`${autopayForm.consented_at}T00:00:00`).toISOString(),
        consent_expires_at: new Date(`${autopayForm.consent_expires_at}T23:59:59`).toISOString(),
        max_amount: Number(autopayForm.max_amount),
      }))
    }, 'Pengaturan debit otomatis belum tersimpan.')
  }

  const method = methods.find((item) => item.id === autopay?.payment_method_id)
  const tabs: Array<{ id: Tab; label: string }> = [
    { id: 'summary', label: 'Ringkasan' },
    { id: 'extras', label: 'Add-on dan kupon' },
    ...(canManagePayments ? [{ id: 'payments' as Tab, label: 'Pembayaran' }] : []),
  ]

  return (
    <>
      <Modal open={open} onClose={onClose} title={detail?.customer?.name ?? 'Detail langganan'} size="wide" trapFocus>
        {loadError ? (
          <p role="alert" className="text-[14px] text-void">{loadError}</p>
        ) : !detail ? (
          <p className="text-[14px] text-body">Memuat detail langganan…</p>
        ) : (
          <>
            <div className="-mt-2 flex items-start justify-between gap-6">
              <div className="text-[14px] text-body">
                {detail.customer?.email && <p>{detail.customer.email}</p>}
                {detail.plan && <p className="mt-1 text-ink">{detail.plan.name}, <span className="tabular">{formatCurrency(detail.plan.price)}</span> per {period}</p>}
                {detail.pending_cancellation && (
                  <p className="mt-2 flex flex-wrap items-center gap-2">
                    <StatusStamp tone="waiting">Menunggu persetujuan pembatalan</StatusStamp>
                    <span className="text-[12px] text-muted">Langganan tetap berjalan sampai admin memutuskan.</span>
                  </p>
                )}
              </div>
              {stamp && <div className="shrink-0 pr-1 pt-1"><StatusStamp tone={stamp.tone} size="large">{stamp.label}</StatusStamp></div>}
            </div>

            <Tabs className="mt-5" label="Bagian detail langganan" items={tabs} value={tab} onChange={setTab} idPrefix="subscription-tab" controls="subscription-panel" />

            <div id="subscription-panel" role="tabpanel" aria-labelledby={`subscription-tab-${tab}`} className="pt-2">
              {tab === 'summary' && (
                <dl>
                  <Row label="Tagihan berikutnya" strong>
                    {formatDate(detail.next_billing_date)}
                    {periodTotal !== null && <span className="block text-[14px] font-semibold text-body">{formatCurrency(periodTotal)}</span>}
                  </Row>
                  {detail.trial_ends_at && <Row label="Trial berakhir">{formatDate(detail.trial_ends_at)}</Row>}
                  <Row label="Mulai berlangganan">{formatDate(detail.start_date)}</Row>
                  {detail.end_date && <Row label="Berakhir">{formatDate(detail.end_date)}</Row>}
                  {detail.product && <Row label="Produk">{detail.product.name}{detail.service ? ` (${detail.service.name})` : ''}</Row>}
                  <Row label="Add-on dan kupon">
                    {(detail.add_ons?.length ?? 0) + (detail.coupons?.length ?? 0) === 0 ? 'Tidak ada' : `${detail.add_ons?.length ?? 0} add-on, ${detail.coupons?.length ?? 0} kupon`}
                  </Row>
                  {canManagePayments && (
                    <Row label="Debit otomatis">
                      {autopay?.enabled ? `Aktif, maksimal ${formatCurrency(autopay.max_amount)}` : 'Belum aktif'}
                      <button type="button" onClick={() => setTab('payments')} className={`${quietButton} ml-3`}>Atur</button>
                    </Row>
                  )}
                </dl>
              )}

              {tab === 'extras' && (
                <div className="space-y-6 pt-2">
                  <section aria-labelledby="extras-addons">
                    <h3 id="extras-addons" className="text-[14px] font-semibold text-ink">Add-on</h3>
                    {(detail.add_ons ?? []).length === 0 ? <p className="mt-2 text-[14px] text-body">Belum ada add-on di langganan ini.</p> : (
                      <ul className="mt-1">
                        {(detail.add_ons ?? []).map((item) => (
                          <li key={item.id} className="doc-line flex items-center justify-between gap-4 border-b py-2.5 text-[14px]">
                            <span className="text-ink">{item.name} <span className="text-body">× {item.quantity}</span></span>
                            <span className="flex items-center gap-4">
                              <span className="tabular text-ink">{formatCurrency(item.price * item.quantity)}</span>
                              {editable && <WriteButton type="button" className={removeButton} onClick={() => removeConfirm.ask({ kind: 'add_on', id: item.add_on_id, name: item.name })}>Lepas</WriteButton>}
                            </span>
                          </li>
                        ))}
                      </ul>
                    )}
                    {editable && (
                      <form onSubmit={submitAddOn} className="mt-3 flex flex-wrap items-end gap-2">
                        <div className="min-w-[200px] flex-1">
                          <Select label="Add-on" hideLabel value={addOnID} onChange={(event) => setAddOnID(event.target.value)}>
                            <option value="">{availableAddOns.length ? 'Pilih add-on' : 'Tidak ada add-on lain untuk plan ini'}</option>
                            {availableAddOns.map((addOn) => <option key={addOn.id} value={addOn.id}>{`${addOn.name}, ${formatCurrency(addOn.price)}`}</option>)}
                          </Select>
                        </div>
                        <input type="number" min={1} max={99} value={quantity} onChange={(event) => setQuantity(Math.max(1, Math.min(99, Number(event.target.value) || 1)))} aria-label="Jumlah add-on" className="doc-field tabular h-[42px] w-20 rounded-[8px] px-3 text-[14px]" />
                        <SubmitButton type="submit" variant="secondary" disabled={!addOnID || busy !== null}>{busy === 'add-on' ? 'Menyimpan…' : 'Tambahkan'}</SubmitButton>
                      </form>
                    )}
                  </section>

                  <section aria-labelledby="extras-coupons">
                    <h3 id="extras-coupons" className="text-[14px] font-semibold text-ink">Kupon</h3>
                    {(detail.coupons ?? []).length === 0 ? <p className="mt-2 text-[14px] text-body">Belum ada kupon di langganan ini.</p> : (
                      <ul className="mt-1">
                        {(detail.coupons ?? []).map((item) => (
                          <li key={item.id} className="doc-line flex items-center justify-between gap-4 border-b py-2.5 text-[14px]">
                            <span>
                              <span className="block font-semibold text-ink">{item.code}</span>
                              <span className="block text-[13px] text-body">{remainingDiscountText(item.duration, item.remaining_cycles)}</span>
                            </span>
                            <span className="flex items-center gap-4">
                              <span className="tabular text-paid">{item.discount_type === 'percentage' ? `Diskon ${item.discount_value}%` : `Diskon ${formatCurrency(item.discount_value)}`}</span>
                              {editable && <WriteButton type="button" className={removeButton} onClick={() => removeConfirm.ask({ kind: 'coupon', id: item.coupon_id, name: item.code })}>Lepas</WriteButton>}
                            </span>
                          </li>
                        ))}
                      </ul>
                    )}
                    {editable && (
                      <form onSubmit={submitCoupon} className="mt-3 flex flex-wrap items-end gap-2">
                        <label htmlFor="detail_coupon_code" className="sr-only">Kode kupon</label>
                        <input id="detail_coupon_code" value={couponCode} onChange={(event) => setCouponCode(event.target.value.toUpperCase())} placeholder="Kode kupon" className="doc-field h-[42px] w-48 rounded-[8px] px-3 text-[14px] placeholder:normal-case placeholder:text-muted" />
                        <SubmitButton type="submit" variant="secondary" disabled={!couponCode.trim() || busy !== null}>{busy === 'coupon' ? 'Menyimpan…' : 'Pakai kupon'}</SubmitButton>
                      </form>
                    )}
                  </section>

                  <ErrorMessage message={actionError} />
                  {editable && <p className="text-[13px] text-body">Perubahan berlaku mulai tagihan berikutnya. Invoice yang sudah terbit tidak berubah.</p>}
                </div>
              )}

              {tab === 'payments' && canManagePayments && (
                <div className="space-y-6 pt-2">
                  <section aria-labelledby="payments-autopay">
                    <h3 id="payments-autopay" className="text-[14px] font-semibold text-ink">Debit otomatis</h3>
                    {autopay?.enabled ? (
                      <>
                        <dl className="mt-1">
                          <Row label="Metode">{method ? `${providerLabel(method.provider)}, disimpan ${formatDate(method.created_at)}` : 'Metode tersimpan'}</Row>
                          <Row label="Batas per tagihan">{formatCurrency(autopay.max_amount)}</Row>
                          <Row label="Persetujuan berlaku sampai">{formatDate(autopay.consent_expires_at)}</Row>
                          <Row label="Bukti persetujuan">{autopay.consent_reference}</Row>
                        </dl>
                        <WriteButton type="button" className={`${removeButton} mt-3`} onClick={() => autopayConfirm.ask('disable')}>Matikan debit otomatis</WriteButton>
                      </>
                    ) : methods.length === 0 ? (
                      <p className="mt-2 text-[14px] text-body">Pelanggan belum punya kartu tersimpan. Kartu tersimpan setelah pelanggan membayar atau memulai trial dengan kartu.</p>
                    ) : detail.status !== 'active' ? (
                      <p className="mt-2 text-[14px] text-body">Debit otomatis bisa diaktifkan setelah langganan berstatus aktif.</p>
                    ) : (
                      <form onSubmit={(event) => { event.preventDefault(); autopayConfirm.ask('enable') }} className="mt-3 grid gap-3 sm:grid-cols-2">
                        <div className="sm:col-span-2">
                          <Select label="Kartu yang didebit" value={autopayForm.payment_method_id} onChange={(event) => setAutopayForm((form) => ({ ...form, payment_method_id: event.target.value }))} required>
                            {methods.map((item) => <option key={item.id} value={item.id}>{`${providerLabel(item.provider)}, disimpan ${formatDate(item.created_at)}${item.is_default ? ' (utama)' : ''}`}</option>)}
                          </Select>
                        </div>
                        <div className="sm:col-span-2">
                          <Input id="autopay_reference" label="Bukti persetujuan pelanggan" placeholder="Nomor formulir atau ID email persetujuan" required maxLength={255} value={autopayForm.consent_reference} onChange={(event) => setAutopayForm((form) => ({ ...form, consent_reference: event.target.value }))} />
                        </div>
                        <Input id="autopay_consented" label="Tanggal persetujuan" type="date" required max={todayInput()} value={autopayForm.consented_at} onChange={(event) => setAutopayForm((form) => ({ ...form, consented_at: event.target.value }))} />
                        <Input id="autopay_expires" label="Berlaku sampai" type="date" required min={todayInput()} value={autopayForm.consent_expires_at} onChange={(event) => setAutopayForm((form) => ({ ...form, consent_expires_at: event.target.value }))} />
                        <Input id="autopay_max" label="Batas per tagihan (Rp)" type="number" required min={5000} max={200000000} value={autopayForm.max_amount} onChange={(event) => setAutopayForm((form) => ({ ...form, max_amount: event.target.value }))} />
                        <div className="flex items-end"><SubmitButton type="submit" className="w-full">Aktifkan debit otomatis</SubmitButton></div>
                      </form>
                    )}
                  </section>

                  <section aria-labelledby="payments-recent">
                    <h3 id="payments-recent" className="text-[14px] font-semibold text-ink">Pembayaran terakhir</h3>
                    {payments.length === 0 ? <p className="mt-2 text-[14px] text-body">Belum ada pembayaran untuk langganan ini.</p> : (
                      <ul className="mt-1">
                        {payments.map((item) => {
                          const itemStamp = paymentStamp(item.status)
                          return (
                            <li key={item.id} className="doc-line flex items-center justify-between gap-4 border-b py-2.5 text-[14px] last:border-0">
                              <span>
                                <span className="block text-ink">{item.invoice_number}</span>
                                <span className="block text-[13px] text-body">{formatDate(item.attempted_at)}, {providerLabel(item.provider)}</span>
                              </span>
                              <span className="flex items-center gap-3">
                                <span className="tabular text-ink">{formatCurrency(item.amount)}</span>
                                <StatusStamp tone={itemStamp.tone}>{itemStamp.label}</StatusStamp>
                              </span>
                            </li>
                          )
                        })}
                      </ul>
                    )}
                  </section>
                </div>
              )}
            </div>
          </>
        )}
      </Modal>

      <ConfirmDialog
        open={removeConfirm.open}
        onClose={removeConfirm.close}
        onConfirm={() => { void confirmRemove() }}
        title={removeConfirm.target?.kind === 'coupon' ? 'Lepas kupon?' : 'Lepas add-on?'}
        description={<><strong className="text-ink">{removeConfirm.target?.name}</strong> dilepas dari langganan ini mulai tagihan berikutnya.</>}
        confirmLabel="Ya, lepas"
        busy={removeConfirm.busy}
        error={removeConfirm.error}
      />
      <ConfirmDialog
        open={autopayConfirm.open}
        onClose={autopayConfirm.close}
        onConfirm={() => { void confirmAutopay() }}
        title={autopayConfirm.target === 'disable' ? 'Matikan debit otomatis?' : 'Aktifkan debit otomatis?'}
        description={autopayConfirm.target === 'disable'
          ? <>Tagihan berikutnya tidak didebit otomatis. Pelanggan membayar sendiri lewat tautan invoice.</>
          : <>Tagihan berikutnya didebit otomatis dari kartu pelanggan, paling banyak <strong className="text-ink">{formatCurrency(Number(autopayForm.max_amount) || 0)}</strong> per tagihan, sampai <strong className="text-ink">{formatDate(autopayForm.consent_expires_at)}</strong>. Pastikan pelanggan sudah menyetujuinya secara tertulis.</>}
        confirmLabel={autopayConfirm.target === 'disable' ? 'Ya, matikan' : 'Ya, aktifkan'}
        tone={autopayConfirm.target === 'disable' ? 'danger' : 'primary'}
        busy={autopayConfirm.busy}
        error={autopayConfirm.error}
      />
    </>
  )
}
