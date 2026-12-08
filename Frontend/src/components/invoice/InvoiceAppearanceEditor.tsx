import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ChangeEvent, type FormEvent } from 'react'
import { ArrowLeft, Check, ImagePlus, RotateCcw, Trash2, Upload } from 'lucide-react'
import { Link } from 'react-router-dom'
import DashboardPageHeader from '../dashboard/DashboardPageHeader'
import GlassPanel from '../ui/GlassPanel'
import Input from '../ui/Input'
import SubmitButton from '../ui/SubmitButton'
import Select from '../ui/Select'
import Tabs from '../ui/Tabs'
import { buttonClass, textButtonClass } from '../ui/buttonStyles'
import ErrorMessage from '../ui/ErrorMessage'
import Textarea from '../ui/Textarea'
import WriteButton from '../ui/WriteButton'
import { ApiError, type InvoiceAppearancePreview, type InvoiceDetail, type JSONMap } from '../../lib/api'
import { emailCopyKinds, emailPlaceholders, maxEmailMessage, maxEmailSubject, placeholderLabels, validateEmailCopy, type EmailCopy, type EmailCopyKind } from '../../lib/emailCopy'
import { accentPresets, defaultAppearance, invoiceFieldLimits, invoiceLayouts, readAppearance, sampleInvoice, storedAppearance, type InvoiceAppearance, type InvoiceLayout } from '../../lib/invoiceAppearance'
import { invoicePrintHTML, type InvoiceIssuer, type InvoicePrintOptions } from '../../lib/printInvoice'
import { READ_ONLY_HINT, useReadOnly } from '../../context/PlatformAccessContext'

const emptyCopy: EmailCopy = { subject: '', message: '' }
const allPreviewTabs = [{ id: 'invoice', label: 'Invoice' }, { id: 'email', label: 'Email' }] as const
type PreviewTab = typeof allPreviewTabs[number]['id']
// A4 at 96 dpi; the preview paper is drawn at this width and scaled to fit.
const PAPER_WIDTH = 794
const PAPER_HEIGHT = 1123

/** Where the edited invoice settings come from: a business or PayLanggan itself. */
export interface InvoiceIssuerSource {
  load: () => Promise<InvoiceIssuer>
  /** Saves the issuer name and the stored invoice settings (meta.invoice). */
  save: (name: string, invoice: JSONMap) => Promise<InvoiceIssuer>
  uploadLogo: (file: File) => Promise<unknown>
  removeLogo: () => Promise<void>
}

export interface InvoiceAppearanceEditorProps {
  source: InvoiceIssuerSource
  back?: { to: string; label: string }
  title: string
  description: string
  identityTitle: string
  /** Shows a name field; a business changes its name in its own settings. */
  editableName?: boolean
  /** Email texts and their server preview; left out for platform invoices. */
  emailPreview?: (settings: JSONMap, kind: EmailCopyKind, signal: AbortSignal) => Promise<InvoiceAppearancePreview>
  sample?: InvoiceDetail
  printOptions?: InvoicePrintOptions
}

function SectionTitle({ title, description }: { title: string; description: string }) {
  return (
    <div className="mb-5">
      <h2 className="text-[15px] font-semibold text-ink">{title}</h2>
      <p className="mt-1 text-[13px] text-body">{description}</p>
    </div>
  )
}

/** Miniature of one invoice layout, drawn in the chosen accent color. */
function LayoutThumbnail({ layout, color }: { layout: InvoiceLayout; color: string }) {
  const line = 'h-1 rounded-full bg-slate-200'
  return (
    <div aria-hidden="true" className="flex h-20 flex-col gap-1.5 rounded-[6px] border border-slate-200 bg-white p-2">
      {layout === 'modern' ? (
        <div className="flex h-5 items-center justify-between rounded-[4px] px-1.5" style={{ background: color }}>
          <span className="h-1 w-6 rounded-full bg-white/80" /><span className="h-1.5 w-4 rounded-full bg-white" />
        </div>
      ) : (
        <div className={`flex items-center justify-between ${layout === 'klasik' ? 'border-b-2 pb-1.5' : 'border-b pb-1'}`} style={{ borderColor: layout === 'klasik' ? color : '#e2e8f0' }}>
          <span className="h-1 w-6 rounded-full bg-slate-300" /><span className="h-1.5 w-4 rounded-full" style={{ background: color }} />
        </div>
      )}
      <span className={`${line} w-10`} />
      <span className={`${line} w-full`} />
      <span className={`${line} w-full`} />
      {layout !== 'ringkas' && <span className={`${line} w-full`} />}
      <span className="ml-auto h-1.5 w-8 rounded-full" style={{ background: color }} />
    </div>
  )
}

/** The printable invoice drawn as a scaled-down A4 sheet. */
function InvoicePaper({ html }: { html: string }) {
  const boxRef = useRef<HTMLDivElement>(null)
  const [scale, setScale] = useState(0.6)
  const [height, setHeight] = useState(PAPER_HEIGHT)

  useLayoutEffect(() => {
    const box = boxRef.current
    if (!box) return
    const update = () => setScale(Math.min(1, box.clientWidth / PAPER_WIDTH))
    update()
    const observer = new ResizeObserver(update)
    observer.observe(box)
    return () => observer.disconnect()
  }, [])

  return (
    <div ref={boxRef} className="w-full">
      <div className="overflow-hidden rounded-[8px] bg-white shadow-[0_8px_30px_rgba(15,23,42,0.12)] ring-1 ring-slate-200 dark:ring-white/10" style={{ height: height * scale }}>
        <iframe
          title="Preview invoice"
          sandbox="allow-same-origin"
          referrerPolicy="no-referrer"
          srcDoc={html}
          className="block origin-top-left border-0 bg-white"
          style={{ width: PAPER_WIDTH, height, transform: `scale(${scale})` }}
          onLoad={(event) => {
            const doc = event.currentTarget.contentDocument
            if (!doc) return
            // Matches the 16mm print margin so the sheet reads like paper.
            doc.body.style.padding = '60px'
            setHeight(Math.max(PAPER_HEIGHT, doc.documentElement.scrollHeight))
          }}
        />
      </div>
    </div>
  )
}

/**
 * Invoice identity, document design and (for businesses) email texts, with a
 * live preview. Used by a business for its customers' invoices and by the
 * Super Admin for PayLanggan's invoices to businesses.
 */
export default function InvoiceAppearanceEditor({ source, back, title, description, identityTitle, editableName = false, emailPreview, sample, printOptions }: InvoiceAppearanceEditorProps) {
  const readOnly = useReadOnly()
  const [issuer, setIssuer] = useState<InvoiceIssuer | null>(null)
  const [name, setName] = useState('')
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
  const [previewTab, setPreviewTab] = useState<PreviewTab>('invoice')
  const example = useMemo(() => sample ?? sampleInvoice(), [sample])
  const withEmails = Boolean(emailPreview)
  const previewTabs = withEmails ? allPreviewTabs : allPreviewTabs.slice(0, 1)

  const kindInfo = emailCopyKinds.find((entry) => entry.kind === emailKind) ?? emailCopyKinds[0]
  const currentCopy = appearance.emails[emailKind] ?? emptyCopy
  const copyError = withEmails ? validateEmailCopy(emailKind, currentCopy) : null
  const invalidKinds = withEmails ? emailCopyKinds.filter((entry) => validateEmailCopy(entry.kind, appearance.emails[entry.kind] ?? emptyCopy) !== null) : []

  function applyIssuer(result: InvoiceIssuer) {
    setIssuer(result)
    setName(result.name)
    setAppearance(readAppearance(result.meta))
  }

  useEffect(() => {
    source.load()
      .then(applyIssuer)
      .catch((err) => setError(err instanceof ApiError ? err.message : 'Gagal memuat tampilan invoice.'))
      .finally(() => setIsLoading(false))
    // The source is fixed for the page's lifetime.
  }, [])

  useEffect(() => {
    if (!emailPreview || !issuer || copyError || previewTab !== 'email') return
    const controller = new AbortController()
    setPreviewBusy(true)
    setPreviewError(null)
    const timer = window.setTimeout(() => {
      emailPreview(storedAppearance(appearance), emailKind, controller.signal)
        .then((result) => { if (!controller.signal.aborted) setPreview(result) })
        .catch((err: unknown) => {
          if (!controller.signal.aborted) setPreviewError(err instanceof ApiError ? err.message : 'Gagal memuat preview email. Silakan coba lagi.')
        })
        .finally(() => { if (!controller.signal.aborted) setPreviewBusy(false) })
    }, 350)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [emailPreview, issuer, appearance, emailKind, previewRetry, copyError, previewTab])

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
  async function reloadLogo() {
    const updated = await source.load()
    setIssuer(updated)
    updateAppearance('logo_url', readAppearance(updated.meta).logo_url)
  }

  async function handleLogoUpload(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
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
      await source.uploadLogo(file)
      await reloadLogo()
      setSuccess('Logo berhasil diunggah dan disimpan.')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal mengunggah logo.')
    } finally {
      setLogoBusy(false)
    }
  }

  async function handleLogoRemove() {
    setLogoBusy(true)
    setError(null)
    try {
      await source.removeLogo()
      await reloadLogo()
      setSuccess('Logo dihapus.')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal menghapus logo.')
    } finally {
      setLogoBusy(false)
    }
  }

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    if (!issuer) return
    if (invalidKinds.length > 0) {
      setEmailKind(invalidKinds[0].kind)
      setError(`Periksa teks email "${invalidKinds[0].label}" sebelum menyimpan.`)
      return
    }
    if (editableName && !name.trim()) {
      setError('Nama penagih wajib diisi.')
      return
    }

    setIsSaving(true)
    setError(null)
    setSuccess(null)
    try {
      applyIssuer(await source.save(editableName ? name.trim() : issuer.name, storedAppearance(appearance)))
      setSuccess('Tampilan invoice berhasil disimpan.')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal menyimpan tampilan invoice.')
    } finally {
      setIsSaving(false)
    }
  }

  const invoiceHtml = useMemo(
    () => issuer ? invoicePrintHTML(example, { name: editableName ? name : issuer.name, meta: { ...(issuer.meta ?? {}), invoice: storedAppearance(appearance) } }, printOptions) : '',
    [issuer, name, editableName, appearance, example, printOptions],
  )

  const hasUnsavedChanges = issuer !== null && (
    JSON.stringify(storedAppearance(appearance)) !== JSON.stringify(storedAppearance(readAppearance(issuer.meta)))
    || (editableName && name !== issuer.name)
  )
  const savedLogo = issuer ? readAppearance(issuer.meta).logo_url : ''
  const customized = Boolean(appearance.emails[emailKind])
  const validColor = /^#[\da-f]{6}$/i.test(appearance.accent_color) ? appearance.accent_color : defaultAppearance.accent_color

  return (
    <div>
      {back && (
        <Link to={back.to} className="mb-5 inline-flex items-center gap-2 text-[13px] font-semibold text-brand hover:underline">
          <ArrowLeft size={16} /> {back.label}
        </Link>
      )}
      <DashboardPageHeader title={title} description={description} />

      <ErrorMessage message={error} className="mb-4" />
      {success && <p role="status" className="mb-4 text-[13px] text-emerald-700 dark:text-emerald-300">{success}</p>}

      {isLoading ? (
        <GlassPanel className="max-w-6xl"><p className="text-[13px] text-body">Memuat pengaturan invoice...</p></GlassPanel>
      ) : (
        <div className="grid max-w-7xl items-start gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(440px,1fr)]">
          <form onSubmit={handleSubmit} className="min-w-0 space-y-6">
            <GlassPanel>
              <SectionTitle title={identityTitle} description={withEmails ? 'Tampil di kop invoice dan email.' : 'Tampil di kop invoice.'} />
              <div className="space-y-5">
                {editableName && (
                  <Input id="invoice_issuer_name" label="Nama penagih" value={name} maxLength={255} required onChange={(event) => { setName(event.target.value); setSuccess(null) }} />
                )}
                <div>
                  <p className="text-[13px] font-medium text-body">Logo</p>
                  <div className="mt-2 flex flex-wrap items-center gap-3">
                    <div className="flex h-16 w-16 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-white/60 bg-paper text-muted">
                      {appearance.logo_url && !logoFailed ? <img src={appearance.logo_url} alt="Preview logo" onError={() => setLogoFailed(true)} className="h-full w-full object-contain p-2" /> : <ImagePlus size={22} />}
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
                  <p className="mt-1 text-[11px] text-muted">Logo yang diunggah langsung tersimpan dan diperkecil otomatis (PNG atau JPG, maksimal 1 MB). URL logo harus alamat HTTPS permanen yang dapat dibuka tanpa login.</p>
                </div>
                <Textarea id="invoice_address" label="Alamat" value={appearance.address} onChange={(event) => updateAppearance('address', event.target.value)} rows={3} placeholder="Alamat yang tampil pada invoice" className="resize-none" />
                <Input id="invoice_tax_id" label="NPWP (opsional)" value={appearance.tax_id} maxLength={invoiceFieldLimits.tax_id} inputMode="numeric" placeholder="01.234.567.8-901.000" onChange={(event) => updateAppearance('tax_id', event.target.value)} />
              </div>
            </GlassPanel>

            <GlassPanel>
              <SectionTitle title="Desain dokumen" description="Berlaku untuk invoice yang dicetak atau disimpan sebagai PDF." />
              <div className="space-y-5">
                <fieldset>
                  <legend className="text-[13px] font-medium text-body">Tata letak</legend>
                  <div className="mt-2 grid grid-cols-3 gap-3">
                    {invoiceLayouts.map((item) => {
                      const selected = appearance.layout === item.id
                      return (
                        <label key={item.id} className={`relative cursor-pointer rounded-[12px] border p-2 transition-colors focus-within:outline focus-within:outline-2 focus-within:outline-brand ${selected ? 'border-brand bg-brand/5' : 'border-border hover:border-brand/50'}`}>
                          <input type="radio" name="invoice_layout" value={item.id} checked={selected} onChange={() => updateAppearance('layout', item.id)} className="sr-only" />
                          <LayoutThumbnail layout={item.id} color={validColor} />
                          <span className="mt-2 block text-[13px] font-semibold text-ink">{item.label}</span>
                          <span className="block text-[11px] leading-4 text-muted">{item.note}</span>
                          {selected && <span className="absolute right-2 top-2 flex size-5 items-center justify-center rounded-full bg-brand text-white"><Check size={12} aria-hidden="true" /></span>}
                        </label>
                      )
                    })}
                  </div>
                </fieldset>

                <div>
                  <p id="invoice_color_label" className="text-[13px] font-medium text-body">Warna aksen</p>
                  <div className="mt-2 flex flex-wrap items-center gap-2" role="group" aria-labelledby="invoice_color_label">
                    {accentPresets.map((preset) => {
                      const selected = appearance.accent_color.toLowerCase() === preset
                      return (
                        <button key={preset} type="button" aria-label={`Warna ${preset}`} aria-pressed={selected} onClick={() => updateAppearance('accent_color', preset)}
                          className={`flex size-8 items-center justify-center rounded-full ring-offset-2 ring-offset-white transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand dark:ring-offset-slate-900 ${selected ? 'ring-2 ring-ink' : ''}`}
                          style={{ background: preset }}>
                          {selected && <Check size={14} className="text-white" aria-hidden="true" />}
                        </button>
                      )
                    })}
                    <label className="ml-1 flex h-9 items-center gap-2 rounded-[8px] border border-border bg-paper px-2" htmlFor="invoice_accent_color">
                      <input id="invoice_accent_color" type="color" value={validColor} onChange={(event) => updateAppearance('accent_color', event.target.value)} className="h-6 w-8 cursor-pointer rounded border-0 bg-transparent p-0" />
                      <span className="font-mono text-[12px] text-ink">{appearance.accent_color}</span>
                      <span className="sr-only">Warna lain</span>
                    </label>
                  </div>
                </div>

                <Textarea id="invoice_payment_instructions" label="Instruksi pembayaran (opsional)" value={appearance.payment_instructions} maxLength={invoiceFieldLimits.payment_instructions} onChange={(event) => updateAppearance('payment_instructions', event.target.value)} rows={3} placeholder={'Transfer ke BCA 1234567890 a.n. PT Nusa Cloud\nSertakan nomor invoice pada berita transfer.'} className="resize-none" />
                <p className="-mt-3 text-[11px] text-muted">Hanya tampil pada invoice yang belum dibayar.</p>

                <div className="grid gap-4 sm:grid-cols-2">
                  <Input id="invoice_signer_name" label="Nama penanda tangan (opsional)" value={appearance.signer_name} maxLength={invoiceFieldLimits.signer_name} placeholder="Sari Wijaya" onChange={(event) => updateAppearance('signer_name', event.target.value)} />
                  <Input id="invoice_signer_title" label="Jabatan" value={appearance.signer_title} maxLength={invoiceFieldLimits.signer_title} placeholder="Direktur" disabled={!appearance.signer_name.trim()} onChange={(event) => updateAppearance('signer_title', event.target.value)} />
                </div>

                <Textarea id="invoice_footer_note" label="Catatan footer invoice" value={appearance.footer_note} onChange={(event) => updateAppearance('footer_note', event.target.value)} rows={2} placeholder="Catatan atau ucapan terima kasih" className="resize-none" />
              </div>
            </GlassPanel>

            {withEmails && (
              <GlassPanel>
                <SectionTitle title="Email pelanggan" description="Pengirim menggunakan alamat PayLanggan atas nama bisnis Anda. Kosongkan subjek atau pesan untuk memakai teks bawaan." />
                <div className="space-y-5">
                  <Select label="Jenis email" value={emailKind} onChange={(event) => { setEmailKind(event.target.value as EmailCopyKind); setPreviewTab('email') }}>
                    {emailCopyKinds.map((entry) => (
                      <option key={entry.kind} value={entry.kind}>{entry.label}{appearance.emails[entry.kind] ? ' (diubah)' : ''}</option>
                    ))}
                  </Select>
                  <p className="text-[12px] text-body">{kindInfo.note}</p>
                  <Input id="email_copy_subject" label="Subjek email" value={currentCopy.subject} maxLength={maxEmailSubject} placeholder={kindInfo.defaults.subject} onFocus={() => setPreviewTab('email')} onChange={(event) => updateCopy('subject', event.target.value)} />
                  <Textarea id="email_copy_message" label="Pesan email" rows={4} maxLength={maxEmailMessage} value={currentCopy.message} placeholder={kindInfo.defaults.message} onFocus={() => setPreviewTab('email')} onChange={(event) => updateCopy('message', event.target.value)} error={copyError ?? undefined} />
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <p className="text-[11px] text-muted">
                      Variabel: {emailPlaceholders[emailKind].map((placeholder) => `{{${placeholder}}} ${placeholderLabels[placeholder].toLowerCase()}`).join(', ')}.
                    </p>
                    <button type="button" onClick={resetCopy} disabled={!customized} className={textButtonClass('brand', 'inline-flex shrink-0 items-center gap-1.5 text-[12px] disabled:opacity-50')}>
                      <RotateCcw size={14} /> Kembalikan ke bawaan
                    </button>
                  </div>
                  <Input id="invoice_reply_to" label="Alamat email balasan bisnis (opsional)" type="email" value={appearance.reply_to} onChange={(event) => updateAppearance('reply_to', event.target.value)} />
                  <label className="flex items-start gap-3 text-[13px] text-body"><input type="checkbox" checked={appearance.auto_send} onChange={(event) => updateAppearance('auto_send', event.target.checked)} className="mt-1 accent-brand" /><span>Siapkan email otomatis ketika invoice baru diterbitkan.<span className="mt-1 block text-[11px] text-muted">Invoice lama tidak dikirim otomatis. Pengiriman sungguhan mengikuti konfigurasi SMTP PayLanggan.</span></span></label>
                </div>
              </GlassPanel>
            )}

            <div className="glass sticky bottom-4 z-10 flex flex-wrap items-center justify-between gap-3 rounded-[12px] px-5 py-3">
              <p className="text-[13px] text-body" aria-live="polite">{hasUnsavedChanges ? 'Ada perubahan yang belum disimpan.' : 'Semua perubahan sudah tersimpan.'}</p>
              <SubmitButton type="submit" disabled={isSaving || !hasUnsavedChanges}>
                {isSaving ? 'Menyimpan...' : 'Simpan Tampilan Invoice'}
              </SubmitButton>
            </div>
          </form>

          <GlassPanel className="min-w-0 self-start overflow-hidden p-0 xl:sticky xl:top-6" aria-busy={previewTab === 'email' && previewBusy}>
            <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-6 py-4">
              <h2 className="text-[14px] font-semibold text-ink">Preview</h2>
              {withEmails && <Tabs items={previewTabs} value={previewTab} onChange={setPreviewTab} label="Jenis preview" variant="segmented" idPrefix="invoice-preview" controls="invoice-preview-panel" />}
            </div>
            <div id="invoice-preview-panel" role={withEmails ? 'tabpanel' : undefined} aria-labelledby={withEmails ? `invoice-preview-${previewTab}` : undefined}>
              {previewTab === 'invoice' ? (
                <div className="space-y-3 p-5">
                  <p className="text-[12px] text-body">Contoh invoice yang belum dibayar. Berubah langsung saat Anda mengedit; {hasUnsavedChanges ? 'simpan agar dipakai saat mencetak invoice.' : 'pengaturan ini dipakai saat mencetak invoice.'}</p>
                  <InvoicePaper html={invoiceHtml} />
                </div>
              ) : (
                <>
                  <div className="border-b border-border px-6 py-4">
                    <p className="text-[13px] font-semibold text-ink">Email: {kindInfo.label.toLowerCase()}</p>
                    <p className="mt-1 text-[12px] text-body">Menggunakan template yang sama dengan email yang dikirim. Data tagihan adalah contoh. NPWP, instruksi pembayaran, tanda tangan, dan tata letak hanya berlaku untuk invoice cetak.</p>
                    <p className="mt-2 text-xs text-body" aria-live="polite">{copyError ? 'Perbaiki teks email untuk memperbarui preview.' : previewBusy ? 'Memperbarui preview...' : previewError ? 'Preview belum diperbarui.' : 'Preview mengikuti pengaturan saat ini.'}</p>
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
                </>
              )}
            </div>
          </GlassPanel>
        </div>
      )}
    </div>
  )
}
