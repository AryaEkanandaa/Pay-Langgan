import { useCallback, useEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { Link, useSearchParams } from 'react-router-dom'
import { AlertCircle, ArrowLeft, ArrowRight, CheckCircle2, Clock3, CreditCard } from 'lucide-react'
import { XenditComponents, type XenditSubmissionEndEvent } from 'xendit-components-web'
import CheckoutShell from '../components/payment/CheckoutShell'
import SubmitButton from '../components/ui/SubmitButton'
import ErrorMessage from '../components/ui/ErrorMessage'
import { buttonClass } from '../components/ui/buttonStyles'
import { useAuth } from '../context/AuthContext'
import {
  ApiError, getMyBusiness, getPlatformPlan, getPlatformSubscription, resumePlatformCheckout,
  simulatePlatformPayment, startPlatformCheckout,
  type PlatformCheckout, type PlatformPlan, type PlatformSubscription,
} from '../lib/api'
import { formatCurrency } from '../lib/format'
import { shortDate } from '../lib/platformRenewal'
import {
  platformCheckoutStep, platformCheckoutSteps, platformCheckoutView, platformConsentRequired,
} from '../lib/platformCheckout'

/** Same auto-debit wording the server records with each consent. */
// Lets a long email wrap after the @ instead of in the middle of a word.
function emailWithBreak(email?: string) {
  const at = email?.indexOf('@') ?? -1
  return email && at > 0 ? <>{email.slice(0, at)}<wbr />{email.slice(at)}</> : email
}

const fallbackConsentText = 'Saya menyetujui pendebitan kartu otomatis sebesar Rp300.000 setiap bulan selama langganan aktif. Saya dapat membatalkan perpanjangan otomatis melalui halaman ini.'
const settingsPath = '/dashboard/pengaturan#langganan-tagihan'

/**
 * /dashboard/bayar-paylanggan: a business admin pays for PayLanggan on the
 * same full-page checkout customers use to pay a business.
 */
export default function PlatformCheckoutPage() {
  const [searchParams] = useSearchParams()
  // Xendit sends the payer back here with these parameters after 3DS.
  const returningFromXendit = searchParams.has('token_request_id')
  const { auth } = useAuth()
  const token = auth?.token
  const [plan, setPlan] = useState<PlatformPlan | null>(null)
  const [subscription, setSubscription] = useState<PlatformSubscription | null>(null)
  const [businessName, setBusinessName] = useState('')
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [reviewStep, setReviewStep] = useState<1 | 2>(1)
  const [consent, setConsent] = useState(false)
  const [busy, setBusy] = useState(false)
  const [session, setSession] = useState<PlatformCheckout | null>(null)
  const [verifying, setVerifying] = useState(returningFromXendit)
  const [paidHere, setPaidHere] = useState(false)
  const [cardReady, setCardReady] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [authenticating, setAuthenticating] = useState(false)
  const cardContainer = useRef<HTMLDivElement>(null)
  const actionContainer = useRef<HTMLDivElement>(null)
  const componentsRef = useRef<XenditComponents | null>(null)
  const resumedAfterReturn = useRef(false)

  const refresh = useCallback(async () => {
    if (!token) return
    try {
      const [p, s, business] = await Promise.all([getPlatformPlan(token), getPlatformSubscription(token), getMyBusiness(token)])
      setPlan(p); setSubscription(s); setBusinessName(business.name)
      setLoadError(null)
    } catch (err) {
      setLoadError(err instanceof ApiError ? err.message : 'Tagihan PayLanggan belum dapat dimuat.')
    } finally { setLoading(false) }
  }, [token])

  useEffect(() => { void refresh() }, [refresh])

  // Back from 3DS: reopen the same session so the SDK can finish it here.
  useEffect(() => {
    if (!token || !returningFromXendit || !subscription?.checkout_available || resumedAfterReturn.current) return
    resumedAfterReturn.current = true
    void resumePlatformCheckout(token).then((value) => {
      if (value.mode === 'COMPONENTS' && value.components_sdk_key) { setSession(value); setVerifying(false) }
    }).catch(() => undefined)
  }, [token, returningFromXendit, subscription?.checkout_available])

  // While a payment may be under way, watch for the invoice to be paid.
  useEffect(() => {
    if (!token || paidHere || (!session && !verifying)) return
    const timer = window.setInterval(() => {
      void getPlatformSubscription(token).then((next) => {
        setSubscription(next)
        if (next.status === 'active' && !next.pending_invoice) {
          setSession(null); setVerifying(false); setPaidHere(true)
        } else if (verifying && !next.checkout_available && !session) {
          setVerifying(false)
        }
      }).catch(() => undefined)
    }, 3000)
    return () => window.clearInterval(timer)
  }, [token, session, verifying, paidHere])

  useEffect(() => {
    if (!session || session.simulated || verifying || !cardContainer.current) return
    const target = cardContainer.current
    const actionTarget = actionContainer.current
    const components = new XenditComponents({ componentsSdkKey: session.components_sdk_key, resume: returningFromXendit })
    componentsRef.current = components
    let cardElement: HTMLElement | null = null
    let actionElement: HTMLElement | null = null
    setCardReady(false)
    const onActionBegin = () => flushSync(() => setAuthenticating(true))
    const onActionEnd = () => setAuthenticating(false)
    const onInit = () => {
      // Created before submit so 3DS opens inside this page, not in a modal.
      actionElement = components.createActionContainerComponent()
      actionElement.style.minHeight = '440px'
      actionElement.style.width = '100%'
      actionTarget?.replaceChildren(actionElement)
      const card = components.getActiveChannels({ filter: 'CARDS' })[0]
      if (!card) { setError('Pembayaran dengan kartu sedang tidak tersedia. Silakan coba lagi nanti.'); return }
      cardElement = components.createChannelComponent(card)
      target.replaceChildren(cardElement)
    }
    const onReady = () => setCardReady(true)
    const onNotReady = () => setCardReady(false)
    const onBegin = () => { setError(null); setSubmitting(true) }
    const onEnd = (event: XenditSubmissionEndEvent) => {
      setAuthenticating(false)
      setSubmitting(false)
      if (event.developerErrorMessage?.type === 'NETWORK_ERROR') {
        setError('Status pembayaran belum dapat dipastikan. Tunggu pembaruan tagihan sebelum mencoba lagi.')
      } else if (event.developerErrorMessage || event.userErrorMessage?.length) {
        setError('Percobaan pembayaran belum berhasil. Periksa pesan dari penyedia pembayaran, lalu coba lagi.')
      } else if (event.reason === 'ACTION_ABORTED' || event.reason === 'REQUEST_ABORTED') {
        setError('Pembayaran dibatalkan. Anda dapat mencoba lagi.')
      }
    }
    const onComplete = () => { setSubmitting(false); setError(null); setVerifying(true) }
    const onExpired = () => {
      setSubmitting(false); setSession(null)
      setError('Waktu pembayaran telah berakhir. Mulai pembayaran lagi.')
      setReviewStep(2)
      void refresh()
    }
    const onFatal = () => { setSubmitting(false); setError('Formulir pembayaran belum dapat ditampilkan. Muat ulang halaman dan coba lagi.') }
    components.addEventListener('action-begin', onActionBegin)
    components.addEventListener('action-end', onActionEnd)
    components.addEventListener('init', onInit)
    components.addEventListener('submission-ready', onReady)
    components.addEventListener('submission-not-ready', onNotReady)
    components.addEventListener('submission-begin', onBegin)
    components.addEventListener('submission-end', onEnd)
    components.addEventListener('session-complete', onComplete)
    components.addEventListener('session-expired-or-canceled', onExpired)
    components.addEventListener('fatal-error', onFatal)
    return () => {
      components.removeEventListener('action-begin', onActionBegin)
      components.removeEventListener('action-end', onActionEnd)
      components.removeEventListener('init', onInit)
      components.removeEventListener('submission-ready', onReady)
      components.removeEventListener('submission-not-ready', onNotReady)
      components.removeEventListener('submission-begin', onBegin)
      components.removeEventListener('submission-end', onEnd)
      components.removeEventListener('session-complete', onComplete)
      components.removeEventListener('session-expired-or-canceled', onExpired)
      components.removeEventListener('fatal-error', onFatal)
      if (componentsRef.current === components) componentsRef.current = null
      if (cardElement) components.destroyComponent(cardElement)
      if (actionElement) components.destroyComponent(actionElement)
      target.replaceChildren()
      actionTarget?.replaceChildren()
    }
  }, [session, returningFromXendit, verifying, refresh])

  /** Opens a new session, or continues the one already open for this invoice. */
  async function openCard() {
    if (!token) return
    const needsConsent = platformConsentRequired(subscription)
    if (needsConsent && !consent) return
    setBusy(true); setError(null)
    try {
      const result = needsConsent ? await startPlatformCheckout(token) : await resumePlatformCheckout(token)
      if (!result.simulated && (result.mode !== 'COMPONENTS' || !result.components_sdk_key)) throw new Error('Formulir pembayaran belum tersedia.')
      setSession(result)
      setVerifying(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Pembayaran belum dapat dimulai.')
      await refresh()
    } finally { setBusy(false) }
  }

  function pay() {
    if (!componentsRef.current || !cardReady || submitting) return
    setError(null)
    try {
      // The SDK checks the action container's size synchronously; show it
      // before submit so 3DS cannot fall back to a modal.
      flushSync(() => setAuthenticating(true))
      componentsRef.current.submit()
    } catch {
      setAuthenticating(false)
      setError('Periksa kembali data kartu Anda.')
    }
  }

  async function simulatePayment() {
    if (!token) return
    setSubmitting(true); setError(null)
    try {
      await simulatePlatformPayment(token)
      setVerifying(true)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Simulasi pembayaran gagal.')
    } finally { setSubmitting(false) }
  }

  const view = platformCheckoutView({ subscription, hasSession: Boolean(session), verifying, paidHere })
  const step = platformCheckoutStep(view, reviewStep)
  const amount = subscription?.pending_invoice?.amount ?? plan?.amount ?? 300000
  const consentText = plan?.auto_renew_consent_text || fallbackConsentText
  const needsConsent = platformConsentRequired(subscription)
  const period = subscription?.pending_invoice
    ? `${shortDate(subscription.pending_invoice.period_start)} – ${shortDate(subscription.pending_invoice.period_end)}`
    : '1 bulan sejak pembayaran berhasil'
  const backToSettings = <Link to={settingsPath} className="mx-auto mt-2 block w-fit rounded-lg px-3 py-1 text-xs font-semibold text-body underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-brand">Kembali ke pengaturan</Link>
  const locked = busy || submitting || authenticating

  let actions = null
  if (!loading && !loadError) {
    if (view === 'paid') {
      actions = <Link to="/dashboard" className={buttonClass('primary', 'w-full justify-center')}>Kembali ke dashboard</Link>
    } else if (view === 'review') {
      actions = <>
        <div className="checkout-actions flex items-center gap-3">
          {reviewStep === 2 && <button type="button" disabled={locked} onClick={() => setReviewStep(1)} className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-border px-4 text-sm font-semibold disabled:opacity-40"><ArrowLeft size={16} />Kembali</button>}
          {reviewStep === 1
            ? <SubmitButton type="button" onClick={() => { setError(null); setReviewStep(2) }} className="w-full justify-center gap-2">Lanjut<ArrowRight size={16} /></SubmitButton>
            : <SubmitButton type="button" onClick={() => { void openCard() }} disabled={locked || (needsConsent && !consent)} className="flex-1 justify-center gap-2">{busy ? 'Menyiapkan...' : 'Lanjut'}<ArrowRight size={16} /></SubmitButton>}
        </div>
        {backToSettings}
      </>
    } else if (view === 'card' && session) {
      actions = <>
        {!authenticating && <div className="checkout-actions flex items-center gap-3">
          {session.simulated
            ? <SubmitButton type="button" onClick={() => { void simulatePayment() }} disabled={submitting} className="flex-1 justify-center gap-2"><CreditCard size={17} />{submitting ? 'Memproses...' : `Simulasikan bayar ${formatCurrency(session.amount)}`}</SubmitButton>
            : <SubmitButton type="button" onClick={pay} disabled={!cardReady || submitting} className="flex-1 justify-center gap-2"><CreditCard size={17} />{submitting ? 'Memproses...' : `Bayar ${formatCurrency(session.amount)}`}</SubmitButton>}
        </div>}
        {backToSettings}
      </>
    } else {
      actions = backToSettings
    }
  }

  return (
    <CheckoutShell step={step} stepLabels={platformCheckoutSteps} actions={actions}>
      {loading ? <p role="status">Memuat tagihan PayLanggan...</p> : loadError ? <p role="alert" className="text-red-600 dark:text-red-300">{loadError}</p> : view === 'paid' ? (
        <section className="space-y-5 py-6 text-center">
          <CheckCircle2 className="mx-auto text-emerald-600" size={48} />
          <h1 className="font-display text-2xl font-bold">Pembayaran berhasil</h1>
          <p className="text-sm text-body">Langganan PayLanggan untuk {businessName} sudah aktif.</p>
          <div className="rounded-2xl border border-border bg-white/70 p-5 dark:bg-white/5">
            <p className="font-semibold">{plan?.name ?? 'PayLanggan Bulanan'}</p>
            <p className="mt-2 text-2xl font-bold">{formatCurrency(amount)}</p>
            <p className="mt-2 text-sm text-body">Aktif sampai {shortDate(subscription?.paid_through)}</p>
          </div>
        </section>
      ) : view === 'not_needed' ? (
        <section className="space-y-3 py-6">
          <CheckCircle2 className="text-emerald-600" />
          <h1 className="text-xl font-bold">Tidak ada tagihan yang perlu dibayar</h1>
          <p className="text-sm text-body">Langganan PayLanggan {businessName} aktif sampai {shortDate(subscription?.paid_through)}.</p>
        </section>
      ) : view === 'legacy' ? (
        <section className="space-y-3 py-6">
          <AlertCircle className="text-amber-600" />
          <h1 className="text-xl font-bold">Sesi pembayaran lama masih aktif</h1>
          <p className="text-sm text-body">Tunggu sesi itu berakhir, lalu buka halaman ini lagi untuk membayar.</p>
        </section>
      ) : (
        <>
          <p className="mb-1 text-xs font-semibold text-brand">{businessName}</p>
          <h1 className="font-display text-xl font-bold leading-7">{step === 1 ? 'Informasi paket' : step === 2 ? 'Persetujuan pembayaran' : authenticating ? 'Verifikasi kartu' : 'Pembayaran kartu'}</h1>
          {step === 1 && <section className="mt-4 space-y-4">
            <div className="rounded-2xl border border-border bg-white/70 p-5 dark:bg-white/5">
              <h2 className="text-lg font-semibold">{plan?.name ?? 'PayLanggan Bulanan'}</h2>
              <p className="mt-1 text-sm text-body">Langganan bulanan PayLanggan</p>
              <div className="mt-4 flex justify-between gap-4 text-sm"><span className="text-body">Periode</span><span className="text-right font-medium">{period}</span></div>
              <div className="mt-5 flex items-center justify-between gap-3 border-t border-border pt-4"><span className="text-sm text-body">Total pembayaran</span><strong className="text-xl">{formatCurrency(amount)}</strong></div>
            </div>
            <p className="text-sm text-body">Periksa paket dan rincian tagihan sebelum melanjutkan.</p>
          </section>}
          {step === 2 && <section className="mt-4 space-y-4">
            <div className="rounded-2xl border border-border bg-white/70 p-5 text-sm dark:bg-white/5">
              <div className="flex justify-between gap-4"><span className="text-body">Bisnis</span><span className="text-right font-medium">{businessName}</span></div>
              <div className="mt-3 flex justify-between gap-4"><span className="shrink-0 text-body">Email admin</span><span className="min-w-0 text-right font-medium [overflow-wrap:anywhere]">{emailWithBreak(auth?.user.email)}</span></div>
              <div className="mt-3 flex justify-between gap-4"><span className="text-body">Perpanjangan</span><span className="text-right font-medium">Debit kartu otomatis setiap bulan</span></div>
            </div>
            {needsConsent
              ? <label className="flex items-start gap-3 text-sm text-body"><input type="checkbox" checked={consent} onChange={(event) => setConsent(event.target.checked)} className="mt-1 size-4 accent-brand" /><span>Saya menyetujui pembayaran {formatCurrency(amount)} sekarang. {consentText}</span></label>
              : <p className="text-sm text-body">Persetujuan debit otomatis sudah tercatat saat pembayaran ini dimulai. Lanjutkan untuk membuka formulir kartu.</p>}
            <ErrorMessage message={error} />
          </section>}
          {step === 3 && <section className="mt-2 space-y-3">
            <div className="flex justify-between gap-4 rounded-xl border border-border bg-white/60 px-4 py-2 text-sm dark:bg-white/5"><span>{plan?.name ?? 'PayLanggan Bulanan'}</span><strong className="shrink-0">{formatCurrency(amount)}</strong></div>
            {view === 'verifying'
              ? <div role="status" className="flex items-start gap-3 py-6 text-brand"><Clock3 size={22} /><p className="text-sm">Kami sedang memastikan pembayaran Anda. Status akan diperbarui secara otomatis.</p></div>
              : session?.simulated
                ? <p className="text-sm text-body">Mode pengembangan: Xendit memakai mock, jadi formulir kartu tidak tersedia. Simulasikan pembayaran untuk mengaktifkan langganan.</p>
                : <>
                  <div ref={cardContainer} hidden={authenticating} className="checkout-card-fields" aria-label="Formulir pembayaran kartu" />
                  <div ref={actionContainer} hidden={!authenticating} className="min-h-[440px] w-full overflow-hidden rounded-xl" aria-label="Verifikasi pembayaran kartu" />
                </>}
            <ErrorMessage message={error} />
          </section>}
        </>
      )}
    </CheckoutShell>
  )
}
