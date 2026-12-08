import { useEffect, useState, type ChangeEvent, type FormEvent } from 'react'
import { ArrowLeft, ImagePlus, Palette, RotateCcw, Trash2, Upload } from 'lucide-react'
import { Link } from 'react-router-dom'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import GlassPanel from '../../components/ui/GlassPanel'
import Input from '../../components/ui/Input'
import SubmitButton from '../../components/ui/SubmitButton'
import Select from '../../components/ui/Select'
import { buttonClass, textButtonClass } from '../../components/ui/buttonStyles'
import { useAuth } from '../../context/AuthContext'
import { ApiError, getMyBusiness, updateMyBusiness, previewInvoiceAppearance, removeBusinessLogo, uploadBusinessLogo, type InvoiceAppearancePreview, type BusinessDTO, type JSONMap } from '../../lib/api'
import { compactEmailCopy, emailCopyKinds, emailPlaceholders, maxEmailMessage, maxEmailSubject, placeholderLabels, readEmailCopy, validateEmailCopy, type EmailCopy, type EmailCopyKind, type EmailCopyMap } from '../../lib/emailCopy'
import ErrorMessage from '../../components/ui/ErrorMessage'
import Textarea from '../../components/ui/Textarea'
import WriteButton from '../../components/ui/WriteButton'
import { READ_ONLY_HINT, useReadOnly } from '../../context/PlatformAccessContext'

interface InvoiceAppearance {
  logo_url: string
  accent_color: string
  address: string
  footer_note: string
  emails: EmailCopyMap
  reply_to: string
  auto_send: boolean
}

const defaultAppearance: InvoiceAppearance = {
  emails: {},
  reply_to: '',
  auto_send: false,
  logo_url: '',
  accent_color: '#3654ff',
  address: '',
  footer_note: 'Terima kasih telah menggunakan layanan kami.',
}

const emptyCopy: EmailCopy = { subject: '', message: '' }

function readAppearance(meta?: JSONMap | null): InvoiceAppearance {
  const raw = meta?.invoice
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return defaultAppearance

  const saved = raw as Record<string, unknown>
  return {
    emails: readEmailCopy(saved),
    reply_to: typeof saved.reply_to === 'string' ? saved.reply_to : '',
    auto_send: saved.auto_send === true,
    logo_url: typeof saved.logo_url === 'string' ? saved.logo_url : defaultAppearance.logo_url,
    accent_color: typeof saved.accent_color === 'string' ? saved.accent_color : defaultAppearance.accent_color,
    address: typeof saved.address === 'string' ? saved.address : defaultAppearance.address,
    footer_note: typeof saved.footer_note === 'string' ? saved.footer_note : defaultAppearance.footer_note,
  }
}

// The stored settings: empty email kinds are left out, so they use the
// built-in text. Older email_subject/email_message are replaced by emails.
function storedAppearance(appearance: InvoiceAppearance): JSONMap {
  return { ...appearance, emails: compactEmailCopy(appearance.emails) } as unknown as JSONMap
}

export default function InvoiceCustomizationPage() {
  const { auth } = useAuth()
  const readOnly = useReadOnly()
  const token = auth?.token
  const [business, setBusiness] = useState<BusinessDTO | null>(null)
  const [appearance, setAppearance] = useState<InvoiceAppearance>(defaultAppearance)
  const [isLoading, setIsLoading] = useState(true)
  const [isSaving, setIsSaving] = useState(false)
  const [logoBusy, setLogoBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [preview, setPreview] = useState<InvoiceAppearancePreview | null>(null)
  const [emailKind, setEmailKind] = useState<EmailCopyKind>('invoice_issued')
  const [previewBusy, setPreviewBusy] = useState(false)
  const [previewError, setPreviewError] = useState<string | null>(null)
  const [previewHeight, setPreviewHeight] = useState(720)
  const [previewRetry, setPreviewRetry] = useState(0)
  const [logoFailed, setLogoFailed] = useState(false)

  const kindInfo = emailCopyKinds.find((entry) => entry.kind === emailKind) ?? emailCopyKinds[0]
  const currentCopy = appearance.emails[emailKind] ?? emptyCopy
  const copyError = validateEmailCopy(emailKind, currentCopy)
  const invalidKinds = emailCopyKinds.filter((entry) => validateEmailCopy(entry.kind, appearance.emails[entry.kind] ?? emptyCopy) !== null)

  useEffect(() => {
    if (!token) return
    getMyBusiness(token)
      .then((result) => {
        setBusiness(result)
        setAppearance(readAppearance(result.meta))
      })
      .catch((err) => setError(err instanceof ApiError ? err.message : 'Gagal memuat tampilan invoice.'))
      .finally(() => setIsLoading(false))
  }, [token])

  useEffect(() => {
    if (!token || !business || copyError) return
    const controller = new AbortController()
    setPreviewBusy(true)
    setPreviewError(null)
    const timer = window.setTimeout(() => {
      previewInvoiceAppearance(token, storedAppearance(appearance), emailKind, controller.signal)
        .then((result) => { if (!controller.signal.aborted) setPreview(result) })
        .catch((err: unknown) => {
          if (!controller.signal.aborted) setPreviewError(err instanceof ApiError ? err.message : 'Gagal memuat preview email. Silakan coba lagi.')
        })
        .finally(() => { if (!controller.signal.aborted) setPreviewBusy(false) })
    }, 350)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [token, business, appearance, emailKind, previewRetry, copyError])

  function updateAppearance<K extends keyof InvoiceAppearance>(key: K, value: InvoiceAppearance[K]) {
    if (key === 'logo_url') setLogoFailed(false)
    setAppearance((current) => ({ ...current, [key]: value }))
    setSuccess(null)
  }

  function updateCopy(field: keyof EmailCopy, value: string) {
    setAppearance((current) => ({
      ...current,
      emails: { ...current.emails, [emailKind]: { ...(current.emails[emailKind] ?? emptyCopy), [field]: value } },
    }))
    setSuccess(null)
  }

  function resetCopy() {
    setAppearance((current) => {
      const emails = { ...current.emails }
      delete emails[emailKind]
      return { ...current, emails }
    })
    setSuccess(null)
  }

  // Applies a logo change that the server already saved, keeping other
  // unsaved edits on the page.
  function applySavedLogo(updated: BusinessDTO) {
    setBusiness(updated)
    updateAppearance('logo_url', readAppearance(updated.meta).logo_url)
  }

  async function handleLogoUpload(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file || !token) return
    if (!['image/png', 'image/jpeg'].includes(file.type)) {
      setError('Gunakan logo PNG atau JPG agar kompatibel dengan email.')
      return
    }
    if (file.size > 1024 * 1024) {
      setError('Ukuran logo maksimal 1 MB.')
      return
    }
    setLogoBusy(true)
    setError(null)
    try {
      await uploadBusinessLogo(token, file)
      applySavedLogo(await getMyBusiness(token))
      setSuccess('Logo berhasil diunggah dan disimpan.')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal mengunggah logo.')
    } finally {
      setLogoBusy(false)
    }
  }

  async function handleLogoRemove() {
    if (!token) return
    setLogoBusy(true)
    setError(null)
    try {
      await removeBusinessLogo(token)
      applySavedLogo(await getMyBusiness(token))
      setSuccess('Logo dihapus.')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal menghapus logo.')
    } finally {
      setLogoBusy(false)
    }
  }

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (!token || !business) return
    if (invalidKinds.length > 0) {
      setEmailKind(invalidKinds[0].kind)
      setError(`Periksa teks email "${invalidKinds[0].label}" sebelum menyimpan.`)
      return
    }

    setIsSaving(true)
    setError(null)
    setSuccess(null)
    try {
      const updated = await updateMyBusiness(token, {
        meta: { ...(business.meta ?? {}), invoice: storedAppearance(appearance) },
      })
      setBusiness(updated)
      setAppearance(readAppearance(updated.meta))
      setSuccess('Tampilan invoice berhasil disimpan.')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal menyimpan tampilan invoice.')
    } finally {
      setIsSaving(false)
    }
  }

  if (!auth) return null
  const hasUnsavedChanges = business !== null && JSON.stringify(storedAppearance(appearance)) !== JSON.stringify(storedAppearance(readAppearance(business.meta)))
  const savedLogo = business ? readAppearance(business.meta).logo_url : ''
  const customized = Boolean(appearance.emails[emailKind])

  return (
    <div>
      <Link to="/dashboard/pengaturan" className="mb-5 inline-flex items-center gap-2 text-[13px] font-semibold text-brand hover:underline">
        <ArrowLeft size={16} /> Kembali ke Pengaturan Bisnis
      </Link>
      <DashboardPageHeader
        title="Tampilan Invoice"
        description="Sesuaikan invoice dan email yang dikirim PayLanggan kepada pelanggan bisnis Anda."
      />

      <ErrorMessage message={error} className="mb-4" />
      {success && <p className="mb-4 text-[13px] text-emerald-700 dark:text-emerald-300">{success}</p>}

      {isLoading ? (
        <GlassPanel className="max-w-6xl"><p className="text-[13px] text-body">Memuat pengaturan invoice...</p></GlassPanel>
      ) : (
        <div className="grid max-w-6xl gap-6 xl:grid-cols-[minmax(0,0.9fr)_minmax(420px,1.1fr)]">
          <GlassPanel>
            <div className="mb-6 flex items-center gap-3">
              <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-brand/10 text-brand"><Palette size={19} /></span>
              <div>
                <p className="text-[14px] font-semibold text-ink">Identitas Invoice</p>
                <p className="mt-1 text-[13px] text-muted">Pengaturan yang akan digunakan pada dokumen tagihan.</p>
              </div>
            </div>

            <form onSubmit={handleSubmit} className="space-y-5">
              <div>
                <p className="text-[13px] font-medium text-body">Logo bisnis</p>
                <div className="mt-2 flex flex-wrap items-center gap-3">
                  <div className="flex h-16 w-16 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-white/60 bg-paper text-muted">
                    {appearance.logo_url && !logoFailed ? <img src={appearance.logo_url} alt="Preview logo bisnis" onError={() => setLogoFailed(true)} className="h-full w-full object-contain p-2" /> : <ImagePlus size={22} />}
                  </div>
                  <label className={buttonClass('secondary', `cursor-pointer gap-2 text-[12px] ${logoBusy || readOnly ? 'pointer-events-none opacity-60' : ''}`)} aria-disabled={logoBusy || readOnly} title={readOnly ? READ_ONLY_HINT : undefined}>
                    <Upload size={15} /> {logoBusy ? 'Memproses...' : 'Unggah Logo'}
                    <input type="file" accept="image/png,image/jpeg" onChange={handleLogoUpload} disabled={logoBusy || readOnly} className="sr-only" />
                  </label>
                  {savedLogo && (
                    <WriteButton type="button" onClick={handleLogoRemove} disabled={logoBusy} className={textButtonClass('danger', 'inline-flex items-center gap-1.5 text-[12px]')}>
                      <Trash2 size={14} /> Hapus logo
                    </WriteButton>
                  )}
                </div>
                <Input
                  id="invoice_logo_url"
                  label="atau URL Logo"
                  type="url"
                  value={appearance.logo_url.startsWith('data:') ? '' : appearance.logo_url}
                  onChange={(event) => updateAppearance('logo_url', event.target.value)}
                  placeholder="https://contoh.com/logo.png"
                  className="mt-3"
                />
                <p className="mt-1 text-[11px] text-muted">Logo yang diunggah langsung tersimpan dan diperkecil otomatis untuk email (PNG atau JPG, maksimal 1 MB). URL logo harus alamat HTTPS permanen yang dapat dibuka tanpa login.</p>
              </div>

              <label className="block text-left" htmlFor="invoice_accent_color">
                <span className="text-[13px] font-medium text-body">Warna aksen</span>
                <span className="mt-1.5 flex h-11 items-center gap-3 rounded-[8px] border border-white/60 bg-paper px-3">
                  <input id="invoice_accent_color" type="color" value={appearance.accent_color} onChange={(event) => updateAppearance('accent_color', event.target.value)} className="h-7 w-9 cursor-pointer rounded border-0 bg-transparent p-0" />
                  <span className="text-[13px] font-medium text-ink">{appearance.accent_color}</span>
                </span>
              </label>

              <Textarea id="invoice_address" label="Alamat bisnis" value={appearance.address} onChange={(event) => updateAppearance('address', event.target.value)} rows={3} placeholder="Alamat yang tampil pada invoice" className="resize-none" />

              <Textarea id="invoice_footer_note" label="Catatan footer invoice" value={appearance.footer_note} onChange={(event) => updateAppearance('footer_note', event.target.value)} rows={2} placeholder="Catatan atau ucapan terima kasih" className="resize-none" />

              <div className="border-t border-border pt-5">
                <h2 className="text-[14px] font-semibold text-ink">Email pelanggan</h2>
                <p className="mt-1 text-[12px] text-muted">Pengirim menggunakan alamat PayLanggan atas nama bisnis Anda. Kosongkan subjek atau pesan untuk memakai teks bawaan.</p>
              </div>
              <Select label="Jenis email" value={emailKind} onChange={(event) => setEmailKind(event.target.value as EmailCopyKind)}>
                {emailCopyKinds.map((entry) => (
                  <option key={entry.kind} value={entry.kind}>{entry.label}{appearance.emails[entry.kind] ? ' (diubah)' : ''}</option>
                ))}
              </Select>
              <p className="text-[12px] text-body">{kindInfo.note}</p>
              <Input id="email_copy_subject" label="Subjek email" value={currentCopy.subject} maxLength={maxEmailSubject} placeholder={kindInfo.defaults.subject} onChange={(event) => updateCopy('subject', event.target.value)} />
              <Textarea id="email_copy_message" label="Pesan email" rows={4} maxLength={maxEmailMessage} value={currentCopy.message} placeholder={kindInfo.defaults.message} onChange={(event) => updateCopy('message', event.target.value)} error={copyError ?? undefined} />
              <div className="flex flex-wrap items-start justify-between gap-3">
                <p className="text-[11px] text-muted">
                  Variabel: {emailPlaceholders[emailKind].map((name) => `{{${name}}} ${placeholderLabels[name].toLowerCase()}`).join(', ')}.
                </p>
                <button type="button" onClick={resetCopy} disabled={!customized} className={textButtonClass('brand', 'inline-flex shrink-0 items-center gap-1.5 text-[12px] disabled:opacity-50')}>
                  <RotateCcw size={14} /> Kembalikan ke bawaan
                </button>
              </div>
              <Input id="invoice_reply_to" label="Alamat email balasan bisnis (opsional)" type="email" value={appearance.reply_to} onChange={(event) => updateAppearance('reply_to', event.target.value)} />
              <label className="flex items-start gap-3 text-[13px] text-body"><input type="checkbox" checked={appearance.auto_send} onChange={(event) => updateAppearance('auto_send', event.target.checked)} className="mt-1 accent-brand" /><span>Siapkan email otomatis ketika invoice baru diterbitkan.<span className="mt-1 block text-[11px] text-muted">Invoice lama tidak dikirim otomatis. Pengiriman sungguhan mengikuti konfigurasi SMTP PayLanggan.</span></span></label>
              <SubmitButton type="submit" className="w-full" disabled={isSaving}>
                {isSaving ? 'Menyimpan...' : 'Simpan Tampilan Invoice'}
              </SubmitButton>
            </form>
          </GlassPanel>

          <GlassPanel className="self-start overflow-hidden p-0" aria-busy={previewBusy}>
            <div className="border-b border-white/50 px-6 py-5">
              <h2 className="text-[14px] font-semibold text-ink">Preview email: {kindInfo.label.toLowerCase()}</h2>
              <p className="mt-1 text-[13px] text-body">Menggunakan template yang sama dengan email yang dikirim. Data tagihan di bawah adalah contoh. {hasUnsavedChanges ? 'Simpan perubahan agar digunakan pada email baru.' : 'Pengaturan tersimpan digunakan untuk email baru.'}</p>
              <p className="mt-3 text-xs text-body" aria-live="polite">{copyError ? 'Perbaiki teks email untuk memperbarui preview.' : previewBusy ? 'Memperbarui preview...' : previewError ? 'Preview belum diperbarui.' : 'Preview mengikuti pengaturan saat ini.'}</p>
              {previewError && <div role="alert" className="mt-3 text-sm text-red-700 dark:text-red-300">{previewError}<button type="button" className="ml-2 rounded font-semibold underline focus-visible:outline-2 focus-visible:outline-brand" onClick={() => setPreviewRetry((value) => value + 1)}>Coba lagi</button></div>}
              {preview?.logo_warning && <p className="mt-3 rounded-xl bg-amber-50 p-3 text-xs text-amber-900 dark:bg-amber-950 dark:text-amber-200">{preview.logo_warning}</p>}
              {preview && <p className="mt-3 break-words text-[13px] text-body"><span className="font-semibold">Subjek: </span>{preview.subject}</p>}
            </div>
            {preview && <iframe
              title="Preview email pelanggan"
              sandbox="allow-same-origin"
              referrerPolicy="no-referrer"
              srcDoc={preview.html}
              className="block w-full border-0 bg-white"
              style={{ height: previewHeight }}
              onLoad={(event) => {
                const body = event.currentTarget.contentDocument?.body
                if (body) setPreviewHeight(Math.max(440, body.scrollHeight + 48))
              }}
            />}
          </GlassPanel>
        </div>
      )}
    </div>
  )
}
