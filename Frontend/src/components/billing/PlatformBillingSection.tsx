import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import SubscriptionCard from './SubscriptionCard'
import InvoiceHistory from './InvoiceHistory'
import ConfirmDialog from '../ui/ConfirmDialog'
import { buttonClass } from '../ui/buttonStyles'
import { useAuth } from '../../context/AuthContext'
import {
  ApiError, cancelPlatformSubscription, getPlatformInvoices, getPlatformPlan,
  getPlatformSubscription, reconsentPlatformPrice, resumePlatformRenewal,
  type PlatformInvoice, type PlatformPlan, type PlatformSubscription,
} from '../../lib/api'
import { formatCurrency } from '../../lib/format'
import { autoRenewConsentText, needsPlatformPayment } from '../../lib/platformCheckout'
import { billingDate } from './format'
import ErrorMessage from '../ui/ErrorMessage'
import SubmitButton from '../ui/SubmitButton'

/** Same auto-debit wording the server records with each consent. */
const paymentPath = '/dashboard/bayar-paylanggan'

export default function PlatformBillingSection() {
  const navigate = useNavigate()
  const { auth } = useAuth()
  const token = auth?.token
  const [plan, setPlan] = useState<PlatformPlan | null>(null)
  const [subscription, setSubscription] = useState<PlatformSubscription | null>(null)
  const [invoices, setInvoices] = useState<PlatformInvoice[]>([])
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [cancelOpen, setCancelOpen] = useState(false)
  const [renewOpen, setRenewOpen] = useState(false)
  const [renewConsent, setRenewConsent] = useState(false)
  const [renewError, setRenewError] = useState<string | null>(null)
  const [reconsentOpen, setReconsentOpen] = useState(false)
  const [reconsentChecked, setReconsentChecked] = useState(false)
  const [reconsentError, setReconsentError] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const refresh = useCallback(async () => {
    if (!token) return
    try {
      const [p, s, i] = await Promise.all([
        getPlatformPlan(token), getPlatformSubscription(token), getPlatformInvoices(token),
      ])
      setPlan(p); setSubscription(s); setInvoices(i)
      setError(null)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal memuat tagihan PayLanggan.')
    } finally { setLoading(false) }
  }, [token])

  useEffect(() => { void refresh() }, [refresh])

  async function cancel() {
    if (!token || !subscription?.auto_renew) return
    setBusy(true); setError(null)
    try {
      await cancelPlatformSubscription(token)
      setCancelOpen(false)
      setNotice('Perpanjangan otomatis telah dihentikan.')
      await refresh()
    } catch (err) { setError(err instanceof ApiError ? err.message : 'Gagal membatalkan langganan.') }
    finally { setBusy(false) }
  }

  function openRenew() {
    setRenewConsent(false); setRenewError(null); setNotice(null); setRenewOpen(true)
  }

  async function resumeRenewal() {
    if (!token || !renewConsent) return
    setBusy(true); setRenewError(null)
    try {
      const updated = await resumePlatformRenewal(token)
      setSubscription(updated)
      setRenewOpen(false)
      setNotice(`Perpanjangan otomatis aktif lagi. Penagihan berikutnya pada ${billingDate(updated.next_billing_date)}.`)
      await refresh()
    } catch (err) {
      setRenewError(err instanceof ApiError ? err.message : 'Gagal mengaktifkan lagi perpanjangan otomatis.')
      // A 409 means the period ended or the card is gone: show the current state.
      if (err instanceof ApiError && err.status === 409) await refresh()
    } finally { setBusy(false) }
  }

  function openReconsent() {
    setReconsentChecked(false); setReconsentError(null); setNotice(null); setReconsentOpen(true)
  }

  async function reconsent() {
    if (!token || !reconsentChecked) return
    setBusy(true); setReconsentError(null)
    try {
      await reconsentPlatformPrice(token)
      setReconsentOpen(false)
      setNotice('Persetujuan harga baru tersimpan. Pembayaran otomatis berjalan seperti biasa.')
      await refresh()
    } catch (err) {
      setReconsentError(err instanceof ApiError ? err.message : 'Gagal menyimpan persetujuan harga baru.')
      if (err instanceof ApiError && err.status === 409) await refresh()
    } finally { setBusy(false) }
  }

  const consentText = autoRenewConsentText(plan)
  const consentAmount = plan?.auto_renew_consent_amount ?? plan?.amount
  const canPay = Boolean(subscription && !subscription.legacy_checkout_active && (subscription.checkout_available || needsPlatformPayment(subscription)))

  if (loading) return <p className="p-6">Memuat tagihan PayLanggan...</p>
  return <div className="space-y-6">
    <ErrorMessage message={error} className="rounded-lg bg-red-50 p-4 dark:bg-red-950 dark:text-red-200" />
    {notice && <p role="status" className="rounded-lg bg-green-50 p-4 text-green-700 dark:bg-emerald-950 dark:text-emerald-200">{notice}</p>}
    <div className="grid items-start gap-6">
    <SubscriptionCard plan={plan} subscription={subscription} busy={busy} onCancel={() => setCancelOpen(true)} onResumeRenewal={openRenew}>
      {subscription?.legacy_checkout_active && <p className="mt-4 text-sm text-amber-800 dark:text-amber-200">Sesi pembayaran lama masih aktif. Tunggu sesi berakhir sebelum membuat pembayaran baru di halaman ini.</p>}
      {subscription?.needs_reconsent && <div className="mt-5 rounded-[8px] border border-waiting/40 bg-waiting/10 p-4 text-sm text-ink dark:border-amber-400/30 dark:bg-amber-500/10">
        <p>Harga paket berubah. Kartu Anda tidak didebit otomatis di atas jumlah yang pernah Anda setujui sampai Anda menyetujui harga baru.</p>
        <SubmitButton type="button" disabled={busy} onClick={openReconsent} className="mt-3">Setujui harga baru</SubmitButton>
      </div>}
      {canPay && <div className="mt-5 flex flex-wrap items-center gap-3">
        <Link to={paymentPath} className={buttonClass('primary')}>{subscription?.checkout_available ? 'Lanjutkan pembayaran' : `Bayar langganan${plan ? ` ${formatCurrency(plan.amount)}` : ''}`}</Link>
        <p className="text-sm text-body">Pembayaran dibuka di halaman checkout kartu.</p>
      </div>}
    </SubscriptionCard>
    <InvoiceHistory invoices={invoices} resumableInvoiceId={subscription?.checkout_available ? subscription.pending_invoice?.id : undefined} busy={busy} onResume={() => navigate(paymentPath)} />
    </div>
    <ConfirmDialog allowInactive open={cancelOpen} onClose={() => setCancelOpen(false)} onConfirm={() => { void cancel() }} busy={busy} error={error} title="Hentikan perpanjangan otomatis?" description="Periode yang sudah dibayar tetap tercatat hingga tanggal berakhir." confirmLabel="Hentikan perpanjangan otomatis" />
    <ConfirmDialog allowInactive open={renewOpen} onClose={() => setRenewOpen(false)} onConfirm={() => { void resumeRenewal() }} busy={busy} error={renewError} tone="primary" confirmDisabled={!renewConsent}
      title="Aktifkan lagi perpanjangan otomatis?" confirmLabel="Aktifkan lagi" cancelLabel="Batal"
      description={`Kartu yang tersimpan akan ditagih ${plan ? formatCurrency(plan.amount) : 'sesuai harga paket'} pada ${billingDate(subscription?.paid_through)} dan setiap bulan setelahnya.`}>
      <label className="mt-4 flex items-start gap-3 text-sm text-body"><input type="checkbox" checked={renewConsent} onChange={e => setRenewConsent(e.target.checked)} className="mt-1 accent-brand focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand" />
        <span>{consentText}</span>
      </label>
    </ConfirmDialog>
    <ConfirmDialog allowInactive open={reconsentOpen} onClose={() => setReconsentOpen(false)} onConfirm={() => { void reconsent() }} busy={busy} error={reconsentError} tone="primary" confirmDisabled={!reconsentChecked}
      title="Setujui harga baru?" confirmLabel="Setujui" cancelLabel="Batal"
      description={`Kartu yang tersimpan akan didebit otomatis ${consentAmount ? formatCurrency(consentAmount) : 'sesuai harga paket'} per bulan mulai tagihan berikutnya. Tagihan yang sudah terbit sebelum persetujuan ini dibayar manual.`}>
      <label className="mt-4 flex items-start gap-3 text-sm text-body"><input type="checkbox" checked={reconsentChecked} onChange={e => setReconsentChecked(e.target.checked)} className="mt-1 accent-brand focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand" />
        <span>{consentText}</span>
      </label>
    </ConfirmDialog>
  </div>
}
