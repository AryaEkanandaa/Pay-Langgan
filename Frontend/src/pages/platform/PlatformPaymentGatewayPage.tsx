import { useEffect, useState, type FormEvent } from 'react'
import { ExternalLink, KeyRound, ShieldCheck, TriangleAlert } from 'lucide-react'
import { Link } from 'react-router-dom'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import SettingsRow from '../../components/dashboard/SettingsRow'
import SettingsSection from '../../components/dashboard/SettingsSection'
import GatewayMark, { gatewayInfo } from '../../components/payment/GatewayMark'
import XenditCredentialFields from '../../components/payment/XenditCredentialFields'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import CopyButton from '../../components/ui/CopyButton'
import ErrorMessage from '../../components/ui/ErrorMessage'
import GlassPanel from '../../components/ui/GlassPanel'
import Input from '../../components/ui/Input'
import Modal from '../../components/ui/Modal'
import Select from '../../components/ui/Select'
import StatusStamp from '../../components/ui/StatusStamp'
import SubmitButton from '../../components/ui/SubmitButton'
import { useAuth } from '../../context/AuthContext'
import { ApiError, getPlatformGateway, removePlatformGateway, savePlatformGateway, type PlatformGatewaySummary } from '../../lib/api'
import { formatDate } from '../../lib/format'
import { gatewayStatusLabel } from '../../lib/paymentGateway'
import { gatewaySourceLabel, validTOTPCode, xenditKeyModeHint } from '../../lib/platformGateway'

type Environment = 'sandbox' | 'production'

function errorText(err: unknown, fallback: string) {
  return err instanceof ApiError && err.message ? err.message : fallback
}

function TOTPField({ value, onChange, disabled }: { value: string; onChange: (value: string) => void; disabled: boolean }) {
  return <>
    <Input id="gateway-totp" label="Kode autentikator" inputMode="numeric" autoComplete="one-time-code" maxLength={6} placeholder="123456" value={value} onChange={(event) => onChange(event.target.value.replace(/\D/g, ''))} disabled={disabled} required />
    <p className="!mt-1 text-[11px] leading-relaxed text-body">Kode 6 digit dari aplikasi autentikator akun Super Admin Anda.</p>
  </>
}

/** PayLanggan's own Xendit key, used for the subscription fees businesses pay. */
export default function PlatformPaymentGatewayPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const [summary, setSummary] = useState<PlatformGatewaySummary | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [editing, setEditing] = useState(false)
  const [environment, setEnvironment] = useState<Environment>('sandbox')
  const [secret, setSecret] = useState('')
  const [callback, setCallback] = useState('')
  const [code, setCode] = useState('')
  const [showSecrets, setShowSecrets] = useState(false)
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [removing, setRemoving] = useState(false)
  const [removeCode, setRemoveCode] = useState('')
  const [removeError, setRemoveError] = useState<string | null>(null)

  useEffect(() => {
    if (!token) return
    const controller = new AbortController()
    getPlatformGateway(token, controller.signal)
      .then(setSummary)
      .catch((err) => { if (!controller.signal.aborted) setError(errorText(err, 'Gagal memuat pengaturan gateway.')) })
      .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [token])

  function openForm() {
    setEnvironment(summary?.environment ?? 'sandbox')
    setSecret(''); setCallback(''); setCode('')
    setShowSecrets(false); setFormError(null); setEditing(true)
  }
  function closeForm() {
    if (saving) return
    setEditing(false); setSecret(''); setCallback(''); setCode('')
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!token || saving) return
    const modeHint = xenditKeyModeHint(environment, secret)
    if (modeHint) { setFormError(modeHint); return }
    if (!validTOTPCode(code)) { setFormError('Masukkan kode 6 digit dari aplikasi autentikator.'); return }
    setSaving(true); setFormError(null); setNotice(null)
    try {
      const result = await savePlatformGateway(token, { environment, xendit_secret_key: secret, xendit_callback_token: callback, totp_code: code })
      setSummary(result)
      setEditing(false); setSecret(''); setCallback(''); setCode('')
      setNotice(result.status === 'verified'
        ? 'Kunci Xendit disimpan dan sudah diterima Xendit. Semua Super Admin mendapat email pemberitahuan.'
        : 'Kunci Xendit disimpan, tetapi Xendit belum bisa dihubungi untuk memeriksanya. Pastikan key dan modenya benar. Semua Super Admin mendapat email pemberitahuan.')
    } catch (err) {
      setFormError(errorText(err, 'Gagal menyimpan kunci Xendit.'))
      setCode('')
    } finally { setSaving(false) }
  }

  async function remove() {
    if (!token || saving) return
    if (!validTOTPCode(removeCode)) { setRemoveError('Masukkan kode 6 digit dari aplikasi autentikator.'); return }
    setSaving(true); setRemoveError(null); setNotice(null)
    try {
      const result = await removePlatformGateway(token, removeCode)
      setSummary(result)
      setRemoving(false); setRemoveCode('')
      setNotice(result.source === 'env' ? 'Kunci dihapus dari konsol. Pembayaran langganan kembali memakai kunci dari .env server.' : 'Kunci dihapus dari konsol. Belum ada kunci Xendit lain, jadi pembayaran langganan tidak bisa diproses sampai kunci disimpan lagi.')
    } catch (err) {
      setRemoveError(errorText(err, 'Gagal menghapus kunci Xendit.'))
      setRemoveCode('')
    } finally { setSaving(false) }
  }

  const saved = summary?.source === 'database'
  const modeHint = xenditKeyModeHint(environment, secret)

  return (
    <div className="payment-gateway-page w-full min-w-0">
      <DashboardPageHeader title="Payment Gateway PayLanggan" description="Kunci Xendit untuk menerima pembayaran langganan PayLanggan dari bisnis." />
      <ErrorMessage message={error} className="mt-4" />
      {notice && <p role="status" className="mt-4 rounded-xl bg-emerald-50 p-4 text-sm text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200">{notice}</p>}
      {summary?.mock && <p className="mt-4 flex items-start gap-2 rounded-xl bg-amber-50 p-4 text-sm text-amber-900 dark:bg-amber-950 dark:text-amber-200"><TriangleAlert size={16} aria-hidden="true" className="mt-0.5 shrink-0" /><span>Mode simulasi aktif di server (XENDIT_MOCK=true). Pembayaran disimulasikan, dan kunci yang disimpan di sini baru dipakai setelah mode simulasi dimatikan.</span></p>}

      <div className="mt-10 space-y-10">
        <SettingsSection stretch title="Kunci aktif" description="Satu akun Xendit menerima semua pembayaran langganan PayLanggan, termasuk debit otomatis kartu." aside={<GlassPanel>
          <h3 className="mb-6 text-base font-semibold text-ink">Ringkasan konfigurasi</h3>
          <SettingsRow title="Gateway">Xendit</SettingsRow>
          <SettingsRow title="Sumber kunci">{loading ? 'Memuat...' : summary ? gatewaySourceLabel(summary) : '—'}</SettingsRow>
          <SettingsRow title="Mode akun">{saved ? summary?.environment === 'sandbox' ? 'Sandbox' : 'Live' : '—'}</SettingsRow>
          <SettingsRow title="Status" stacked><StatusStamp tone={saved ? summary?.status === 'verified' ? 'paid' : 'info' : summary?.source === 'env' ? 'info' : 'muted'}>{saved && summary?.status ? gatewayStatusLabel({ status: summary.status === 'verified' ? 'verified' : 'configured' }) : summary?.source === 'env' ? 'Memakai .env' : 'Belum aktif'}</StatusStamp></SettingsRow>
        </GlassPanel>}>
          <GlassPanel className="flex min-w-0 flex-col">
            {loading ? <p role="status" className="text-sm text-body">Memuat pengaturan gateway...</p> : summary && <>
              <div className="grid grid-cols-[80px_minmax(0,1fr)] items-start gap-4 sm:flex sm:flex-wrap sm:items-center">
                <GatewayMark provider="xendit" />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2"><h3 className="text-base font-semibold text-ink">{gatewayInfo.xendit.name}</h3>{saved && <StatusStamp tone={summary.environment === 'sandbox' ? 'waiting' : 'paid'}>{summary.environment === 'sandbox' ? 'Sandbox' : 'Live'}</StatusStamp>}</div>
                  <p className="mt-2 text-sm text-body">{saved
                    ? <>Kunci berakhiran <span className="font-mono text-ink">{summary.key_hint}</span>, disimpan {formatDate(summary.updated_at, true)}{summary.updated_by_name ? ` oleh ${summary.updated_by_name}` : ''}.</>
                    : summary.source === 'env' ? 'Memakai XENDIT_SECRET_KEY dan XENDIT_CALLBACK_TOKEN dari .env server.' : 'Belum ada kunci Xendit di konsol maupun di .env server.'}</p>
                </div>
                <div className="col-span-2 flex flex-wrap justify-end gap-2">
                  {saved && <SubmitButton type="button" variant="secondary" onClick={() => { setRemoveCode(''); setRemoveError(null); setRemoving(true) }} className="select-none text-sm">Hapus dari konsol</SubmitButton>}
                  <SubmitButton type="button" onClick={openForm} className="select-none text-sm">{saved ? 'Ganti kunci' : 'Simpan kunci di konsol'}</SubmitButton>
                </div>
              </div>
              {summary.previous_valid_until && <p className="mt-4 text-sm text-body">Webhook dari kunci sebelumnya masih diterima sampai {formatDate(summary.previous_valid_until, true)}.</p>}
              <div className="mt-6 border-t border-slate-200 pt-6 dark:border-slate-700">
                <h3 className="text-sm font-semibold text-ink">URL webhook pembayaran</h3>
                <div className="mt-4 flex min-w-0 flex-wrap items-center gap-3"><pre tabIndex={0} aria-label="URL webhook pembayaran" className="min-w-0 flex-1 overflow-x-auto whitespace-pre rounded-xl bg-paper p-4 font-mono text-xs leading-6 text-ink focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand dark:bg-white/5"><code>{summary.webhook_url}</code></pre><CopyButton text={summary.webhook_url} label="Salin URL" buttonText="Salin URL" /></div>
                <p className="mt-3 text-sm leading-6 text-body">Daftarkan di Xendit untuk event Payment Session Completed dan Expired pada mode akun yang sama.</p>
              </div>
            </>}
          </GlassPanel>
        </SettingsSection>

        <div className="border-t border-slate-200 pt-10 dark:border-slate-700">
          <SettingsSection stretch title="Sebelum mengganti kunci" description="Kunci ini menentukan ke akun Xendit mana semua pembayaran langganan masuk." aside={<GlassPanel>
            <h3 className="text-base font-semibold text-ink">Pengaman</h3>
            <ul className="mt-6 space-y-4 text-sm leading-6 text-body">
              <li>Setiap penyimpanan dan penghapusan meminta kode autentikator.</li>
              <li>Kunci dicek ke Xendit sebelum disimpan; kunci yang ditolak tidak disimpan.</li>
              <li>Semua Super Admin menerima email setiap kali kunci diganti atau dihapus.</li>
              <li>Perubahan tercatat di Aktivitas platform tanpa isi kunci.</li>
            </ul>
            <div className="mt-auto pt-6"><Link to="/dashboard/platform/aktivitas" className="inline-flex select-none items-center gap-2 rounded-lg text-sm font-semibold text-brand focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand dark:text-blue-300">Lihat Aktivitas platform</Link></div>
          </GlassPanel>}>
            <GlassPanel>
              <ul className="list-disc space-y-3 pl-5 text-sm leading-6 text-body">
                <li>Kartu yang disimpan bisnis untuk debit otomatis terikat ke akun Xendit lama. Jika pindah ke akun Xendit lain, bisnis perlu membayar manual sekali agar kartunya tersimpan di akun baru.</li>
                <li>Checkout yang sedang terbuka dibuat dengan kunci lama. Ganti kunci saat tidak ada checkout yang berjalan di halaman Autopay &amp; checkout.</li>
                <li>Webhook yang ditandatangani token lama masih diterima selama 7 hari setelah kunci diganti.</li>
                <li>Menghapus kunci dari konsol mengembalikan pembayaran ke kunci di .env server, jika ada.</li>
              </ul>
            </GlassPanel>
          </SettingsSection>
        </div>
      </div>

      <Modal open={editing} onClose={closeForm} title={saved ? 'Ganti kunci Xendit PayLanggan' : 'Simpan kunci Xendit PayLanggan'} size="wide" trapFocus>
        <div className="grid gap-7 md:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
          <form onSubmit={submit} className="min-w-0 space-y-4 md:border-r md:border-border md:pr-7">
            <div className="mb-5 flex items-center gap-3"><GatewayMark provider="xendit" /><p className="text-[12px] leading-relaxed text-body">Masukkan kredensial akun Xendit milik PayLanggan.</p></div>
            {saved && <p className="rounded-xl border border-amber-200 bg-amber-50 px-3 py-2 text-[12px] text-amber-900 dark:border-amber-900/60 dark:bg-amber-950/40 dark:text-amber-200">Kunci berakhiran {summary?.key_hint} akan diganti. Pembayaran langganan berikutnya memakai kunci baru.</p>}
            <Select id="gateway-environment" label="Mode akun" value={environment} disabled={saving} onChange={(event) => setEnvironment(event.target.value as Environment)}><option value="sandbox">Sandbox (pengujian)</option><option value="production">Production (transaksi nyata)</option></Select>
            <XenditCredentialFields secret={secret} callback={callback} onSecret={(event) => setSecret(event.target.value)} onCallback={(event) => setCallback(event.target.value)} showSecrets={showSecrets} disabled={saving} />
            {modeHint && <p className="!mt-1 text-[11px] text-amber-800 dark:text-amber-300">{modeHint}.</p>}
            <label className="flex items-center gap-2 text-[12px] text-body"><input type="checkbox" checked={showSecrets} onChange={(event) => setShowSecrets(event.target.checked)} disabled={saving} className="accent-brand" />Tampilkan nilai yang sedang diisi</label>
            <TOTPField value={code} onChange={setCode} disabled={saving} />
            <div className="flex items-start gap-2 rounded-xl bg-emerald-50 p-3 text-[11px] leading-relaxed text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200"><ShieldCheck size={16} className="mt-0.5 shrink-0" /><p>Kredensial disimpan terenkripsi dan tidak ditampilkan kembali setelah disimpan.</p></div>
            <ErrorMessage message={formError} />
            <div className="flex justify-end gap-2 border-t border-border pt-4"><SubmitButton type="button" variant="secondary" onClick={closeForm} disabled={saving}>Batal</SubmitButton><SubmitButton type="submit" disabled={saving || !secret.trim() || !callback.trim() || !validTOTPCode(code)}>{saving ? 'Memeriksa dan menyimpan...' : 'Simpan kunci'}</SubmitButton></div>
          </form>
          <aside className="min-w-0">
            <div className="rounded-2xl bg-brand/5 p-5"><span className="mb-4 flex size-10 items-center justify-center rounded-xl bg-brand/10 text-brand"><KeyRound size={20} /></span><h3 className="text-[15px] font-semibold text-ink">Panduan</h3>
              <ol className="mt-5 space-y-5">{[
                ['Pilih mode akun', 'Secret key sandbox diawali xnd_development_, production diawali xnd_production_.'],
                ['Salin kredensial', 'Secret API Key dan Webhook Verification Token dari dashboard Xendit PayLanggan.'],
                ['Daftarkan webhook', 'Pastikan URL webhook pembayaran di halaman ini terdaftar di Xendit pada mode yang sama.'],
                ['Coba pembayaran', 'Bayar satu tagihan uji, lalu periksa halaman Tagihan platform.'],
              ].map(([title, description], index) => <li key={title} className="flex gap-3"><span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-brand/10 text-[11px] font-bold text-brand">{index + 1}</span><div><p className="text-[12px] font-semibold text-ink">{title}</p><p className="mt-1 text-[11px] leading-relaxed text-body">{description}</p></div></li>)}</ol>
            </div>
            <a href={gatewayInfo.xendit.documentation} target="_blank" rel="noreferrer" className="mt-5 inline-flex items-center gap-2 text-[12px] font-semibold text-brand hover:underline">Dokumentasi Xendit<ExternalLink size={14} /></a>
          </aside>
        </div>
      </Modal>

      <ConfirmDialog
        open={removing}
        onClose={() => { if (!saving) setRemoving(false) }}
        onConfirm={() => { void remove() }}
        title="Hapus kunci Xendit dari konsol?"
        description={summary?.source === 'database' ? 'Pembayaran langganan kembali memakai kunci Xendit dari .env server. Jika .env tidak berisi kunci, pembayaran langganan berhenti sampai kunci disimpan lagi. Webhook dari kunci yang dihapus tidak diterima lagi.' : ''}
        confirmLabel="Hapus kunci"
        busy={saving}
        error={removeError}
        confirmDisabled={!validTOTPCode(removeCode)}
      >
        <div className="mt-4 space-y-4"><TOTPField value={removeCode} onChange={setRemoveCode} disabled={saving} /></div>
      </ConfirmDialog>
    </div>
  )
}
