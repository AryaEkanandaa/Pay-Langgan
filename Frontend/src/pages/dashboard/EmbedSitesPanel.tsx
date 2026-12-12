import { useEffect, useMemo, useState } from 'react'
import { RefreshCw, Trash2 } from 'lucide-react'
import CopyButton from '../../components/ui/CopyButton'
import GlassPanel from '../../components/ui/GlassPanel'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import InfoTip from '../../components/ui/InfoTip'
import SubmitButton from '../../components/ui/SubmitButton'
import StatusStamp from '../../components/ui/StatusStamp'
import Tabs from '../../components/ui/Tabs'
import InstallProgress from '../../components/integration/InstallProgress'
import IntegrationHelp from '../../components/integration/IntegrationHelp'
import StepCard, { StepSection } from '../../components/integration/StepCard'
import { BrowserFrame, PricingPreview, StyledButtonPreview, periodLabel } from '../../components/integration/EmbedPreview'
import { ColorField, SnippetView, VariantPicker } from '../../components/integration/fields'
import { installProgress, installSummary, normalizeWebsite } from '../../lib/embedInstall'
import {
  API_BASE_URL, createEmbedSite, listEmbedSites, listPlans, listProducts, listAddOns, revokeEmbedSite, updateEmbedSiteOrigin,
  type EmbedSite, type Plan, type Product, type AddOn, type CheckoutAddOnSelection,
} from '../../lib/api'
import {
  BUTTON_LABEL_MAX, DEFAULT_BUTTON_COLOR, MAX_PRICING_PLANS, bodySnippet, checkoutElement,
  defaultButtonStyle, headerCode as buildHeaderCode, headerSnippet, pricingTableElement,
  type ButtonStyle, type SnippetPlatform,
} from '../../lib/embedSnippets'
import { formatCurrency } from '../../lib/format'
import { isSellable } from '../../lib/catalog'
import { useAuth } from '../../context/AuthContext'
import Select from '../../components/ui/Select'
import Input from '../../components/ui/Input'
import ErrorMessage from '../../components/ui/ErrorMessage'
import WriteButton from '../../components/ui/WriteButton'

type EmbedMode = 'button' | 'pricing'

const modeTabs = [{ id: 'button', label: 'Tombol per plan' }, { id: 'pricing', label: 'Tabel harga' }] as const

const tips = {
  script: 'Skrip ini memuat tombol dan tabel harga PayLanggan di website Anda. Cukup dipasang sekali di setiap halaman yang menjual langganan.',
  siteId: 'Penanda bisnis Anda di dalam skrip. Aman ditampilkan di website. Jika dicabut, semua tombol yang memakainya berhenti bekerja.',
  buttonStyle: 'Polos mengikuti tampilan tombol website Anda. Solid dan Garis memakai warna yang Anda pilih.',
  addOns: 'Add-on yang sudah tercentang saat pelanggan membuka checkout. Pelanggan masih bisa mengubahnya.',
  coupon: 'Kupon yang langsung terpasang di checkout. Total akhir tetap dihitung ulang oleh PayLanggan.',
  highlight: 'Kartu plan ini diberi tanda "Paling populer" dan warna aksen.',
  website: 'Hanya halaman di domain ini yang dihitung sebagai pemasangan. Tulis tanpa path, misalnya https://tokoanda.com.',
  check: 'Skrip melapor ke PayLanggan saat halaman website Anda dibuka. Buka halaman Anda sekali, lalu periksa di sini.',
}

const secondaryButton = 'doc-line inline-flex h-10 items-center gap-2 rounded-[8px] border px-4 text-[14px] font-semibold text-ink transition-colors hover:bg-canvas focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand disabled:opacity-50'

async function loadPlans(token: string) {
  const first = await listPlans(token, { page: 1, limit: 100 })
  const items = [...first.items]
  for (let page = 2; items.length < first.total; page++) {
    const next = await listPlans(token, { page, limit: 100 })
    if (next.items.length === 0) break
    items.push(...next.items)
  }
  return items
}

async function loadProducts(token: string) {
  const first = await listProducts(token, { page: 1, limit: 100 })
  const items = [...first.items]
  for (let page = 2; items.length < first.total; page++) {
    const next = await listProducts(token, { page, limit: 100 })
    if (next.items.length === 0) break
    items.push(...next.items)
  }
  return items
}

function clockTime(date: Date) {
  return date.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })
}

export default function EmbedSitesPanel() {
  const { auth } = useAuth()
  const token = auth?.token
  const [sites, setSites] = useState<EmbedSite[]>([])
  const [plans, setPlans] = useState<Plan[]>([])
  const [products, setProducts] = useState<Product[]>([])
  const [addOnCatalog, setAddOnCatalog] = useState<AddOn[]>([])
  const [buttonAddOns, setButtonAddOns] = useState<CheckoutAddOnSelection[]>([])
  const [buttonCoupon, setButtonCoupon] = useState('')
  const [plansLoaded, setPlansLoaded] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [revokeTarget, setRevokeTarget] = useState<EmbedSite | null>(null)
  const [buttonPlanIds, setButtonPlanIds] = useState<Record<string, string>>({})
  const [siteId, setSiteId] = useState<string | null>(null)
  const [productId, setProductId] = useState<string | null>(null)
  const [websiteDraft, setWebsiteDraft] = useState<string | null>(null)
  const [websiteError, setWebsiteError] = useState<string | null>(null)
  const [checking, setChecking] = useState(false)
  const [checkError, setCheckError] = useState<string | null>(null)
  const [checkedAt, setCheckedAt] = useState(() => new Date())
  // Step that turned done on the last "Periksa sekarang"; its check mark animates in once.
  const [justDone, setJustDone] = useState<string | null>(null)
  const [mode, setMode] = useState<EmbedMode>('button')
  const [platform, setPlatform] = useState<SnippetPlatform>('html')
  const [buttonStyle, setButtonStyle] = useState<ButtonStyle>(defaultButtonStyle)
  // null: semua plan produk (maksimal 6) sampai pengguna mengubah centang.
  const [pricingSelection, setPricingSelection] = useState<string[] | null>(null)
  const [pricingHighlight, setPricingHighlight] = useState<string | null>(null)
  const [pricingColor, setPricingColor] = useState(DEFAULT_BUTTON_COLOR)

  useEffect(() => {
    if (!token) return
    let active = true
    async function loadAddOnCatalog() {
      const first = await listAddOns(token!, { page: 1, limit: 100 })
      const items = [...first.items]
      for (let page = 2; items.length < first.total; page++) {
        const next = await listAddOns(token!, { page, limit: 100 }); if (!next.items.length) break; items.push(...next.items)
      }
      return items
    }
    void Promise.allSettled([listEmbedSites(token), loadPlans(token), loadProducts(token), loadAddOnCatalog()]).then(([siteResult, planResult, productResult, addOnResult]) => {
      if (!active) return
      if (siteResult.status === 'fulfilled') {
        setSites(siteResult.value)
        setSiteId(siteResult.value.find((site) => !site.revoked_at)?.id ?? null)
      }
      if (planResult.status === 'fulfilled') setPlans(planResult.value)
      if (productResult.status === 'fulfilled') setProducts(productResult.value)
      if (addOnResult.status === 'fulfilled') setAddOnCatalog(addOnResult.value)
      setPlansLoaded(true)
      const failures = [
        addOnResult.status === 'rejected' && 'Gagal memuat katalog add-on',
        siteResult.status === 'rejected' && `Gagal memuat ID integrasi: ${siteResult.reason instanceof Error ? siteResult.reason.message : 'Kesalahan server'}`,
        planResult.status === 'rejected' && `Gagal memuat plan: ${planResult.reason instanceof Error ? planResult.reason.message : 'Kesalahan server'}`,
        productResult.status === 'rejected' && `Gagal memuat produk: ${productResult.reason instanceof Error ? productResult.reason.message : 'Kesalahan server'}`,
      ].filter(Boolean)
      if (failures.length) setError(`${failures.join('. ')}. Pastikan backend terbaru berjalan dan migrasi sudah diterapkan.`)
    })
    return () => { active = false }
  }, [token])

  async function create() {
    if (!token || busy) return
    setBusy(true); setError(null)
    try {
      const site = await createEmbedSite(token)
      setSites((current) => [site, ...current])
      setSiteId(site.id)
    } catch (err) { setError(err instanceof Error ? err.message : 'Gagal membuat ID integrasi.') }
    finally { setBusy(false) }
  }

  async function saveWebsite(site: EmbedSite) {
    if (!token || busy || websiteDraft === null) return
    const origin = normalizeWebsite(websiteDraft)
    if (origin === null) { setWebsiteError('Masukkan domain tanpa path, misalnya https://tokoanda.com.'); return }
    setBusy(true); setWebsiteError(null)
    try {
      const updated = await updateEmbedSiteOrigin(token, site.id, origin)
      setSites((current) => current.map((item) => item.id === updated.id ? updated : item))
      setWebsiteDraft(null)
      setCheckedAt(new Date())
    } catch (err) { setWebsiteError(err instanceof Error ? err.message : 'Gagal menyimpan domain website.') }
    finally { setBusy(false) }
  }

  async function checkNow() {
    if (!token || checking) return
    const before = activeSite ? installProgress(activeSite) : null
    setChecking(true); setCheckError(null); setJustDone(null)
    try {
      const next = await listEmbedSites(token)
      setSites(next)
      setCheckedAt(new Date())
      const after = installProgress(next.find((site) => site.id === activeSite?.id && !site.revoked_at))
      setJustDone(after.find((step, index) => step.id === 'periksa' && step.done && !before?.[index].done)?.id ?? null)
    } catch (err) { setCheckError(err instanceof Error ? err.message : 'Status pemasangan belum dapat diperiksa.') }
    finally { setChecking(false) }
  }

  async function revoke(site: EmbedSite) {
    if (!token || busy) return
    setBusy(true); setError(null)
    try {
      await revokeEmbedSite(token, site.id)
      setRevokeTarget(null)
      setSites((current) => current.map((item) => item.id === site.id ? { ...item, revoked_at: new Date().toISOString() } : item))
    } catch (err) { setError(err instanceof Error ? err.message : 'Gagal mencabut ID integrasi.') }
    finally { setBusy(false) }
  }

  function chooseProduct(id: string) {
    setProductId(id)
    setPricingSelection(null)
    setPricingHighlight(null)
  }

  const activeSites = sites.filter((site) => !site.revoked_at)
  const activeSite = activeSites.find((site) => site.id === siteId) ?? activeSites[0]
  const availablePlans = activeSite ? plans.filter((plan) => plan.trial_days >= 0 && plan.price >= 5000 && plan.price <= 200000000 && Number.isInteger(plan.price) && ['monthly', 'yearly'].includes(plan.billing_cycle) && isSellable(plan) && products.some((product) => product.id === plan.product_id && product.status === 'active' && !product.archived_at)) : []
  const allowedProducts = products.filter((product) => availablePlans.some((plan) => plan.product_id === product.id))
  const selectedProductId = allowedProducts.some((product) => product.id === productId) ? productId : allowedProducts[0]?.id
  const productPlans = availablePlans.filter((plan) => plan.product_id === selectedProductId)
  const selectedPlanId = productPlans.some((plan) => plan.id === buttonPlanIds[activeSite?.id ?? 0])
    ? buttonPlanIds[activeSite?.id ?? 0]
    : productPlans[0]?.id
  const selectedPlan = plans.find((plan) => plan.id === selectedPlanId)
  const compatibleAddOns = addOnCatalog.filter((item) => item.visible_in_checkout && isSellable(item) && item.attachments.some((link) => link.product_id === selectedPlan?.product_id) && item.billing_cycle === selectedPlan?.billing_cycle)
  const selectedAddOns = useMemo(() => buttonAddOns.filter((item) => addOnCatalog.some((addon) => addon.visible_in_checkout && isSellable(addon) && addon.id === item.add_on_id && addon.attachments.some((link) => link.product_id === selectedPlan?.product_id) && addon.billing_cycle === selectedPlan?.billing_cycle)), [buttonAddOns, addOnCatalog, selectedPlan])

  const pricingCandidates = productPlans.filter((plan) => plan.public_id)
  const pricingPlans = (pricingSelection === null
    ? pricingCandidates.slice(0, MAX_PRICING_PLANS)
    : pricingCandidates.filter((plan) => pricingSelection.includes(plan.id))).slice(0, MAX_PRICING_PLANS)
  const highlightPlan = pricingPlans.find((plan) => plan.id === pricingHighlight) ?? null
  const pricingFull = pricingPlans.length >= MAX_PRICING_PLANS

  function togglePricingPlan(plan: Plan, checked: boolean) {
    const current = pricingPlans.map((item) => item.id)
    const next = checked ? [...current, plan.id] : current.filter((id) => id !== plan.id)
    // Urutan kartu mengikuti urutan plan di katalog.
    setPricingSelection(pricingCandidates.filter((item) => next.includes(item.id)).map((item) => item.id))
  }

  const headerCode = useMemo(() => activeSite ? buildHeaderCode(window.location.origin, activeSite.public_id, API_BASE_URL) : '', [activeSite])
  const buttonOptions = selectedPlan?.public_id ? { planPublicId: selectedPlan.public_id, planName: selectedPlan.name, addOns: selectedAddOns, coupon: buttonCoupon, style: buttonStyle } : null
  const bodyElement = mode === 'button'
    ? (buttonOptions ? checkoutElement(buttonOptions) : null)
    : (pricingPlans.length ? pricingTableElement(pricingPlans.map((plan) => plan.public_id), { highlight: highlightPlan?.public_id, color: pricingColor }) : null)
  const header = headerSnippet(platform, headerCode)
  const body = bodyElement ? bodySnippet(platform, bodyElement) : null
  const period = selectedPlan?.billing_cycle === 'monthly' ? 'bulanan' : 'tahunan'
  const steps = installProgress(activeSite, checkedAt)

  const productSelect = activeSite && <Select id={`embed-product-${activeSite.id}`} label="Produk" value={selectedProductId ?? ''} onChange={(event) => chooseProduct(event.target.value)} disabled={allowedProducts.length === 0}>
    {allowedProducts.length === 0 && <option value="">Belum ada produk</option>}
    {allowedProducts.map((product) => <option key={product.id} value={product.id}>{product.name}</option>)}
  </Select>

  const summary = activeSite ? installSummary(activeSite, checkedAt) : null
  const editingWebsite = Boolean(activeSite) && (websiteDraft !== null || !activeSite?.origin)
  const previewCaption = mode === 'button'
    ? `${selectedPlan ? `Checkout langganan dalam rupiah, ditagih ${period}. ` : ''}${buttonStyle.variant === 'polos' ? 'Tombol polos mengikuti CSS website Anda; preview ini hanya gambaran.' : 'Preview tampilan tombol. Tidak membuat pesanan.'}`
    : 'Contoh dari data katalog. Di website, harga diambil saat halaman dibuka.'

  return <section aria-label="Instalasi skrip drop-in" className="space-y-6">
    <ErrorMessage message={error} className="rounded-xl bg-red-50 p-4 dark:bg-red-950/40" />
    <InstallProgress steps={steps} justDone={justDone} />
    <div className="grid items-start gap-6 min-[1100px]:grid-cols-[minmax(0,1fr)_400px]">
      <div className="min-w-0 space-y-6">
        <StepCard id="langkah-skrip" number={1} title="Pasang skrip" tip={tips.script}>
          {activeSite ? <div className="space-y-5">
            <div className="doc-line flex flex-wrap items-center gap-x-3 gap-y-1 rounded-[8px] border bg-paper py-1.5 pl-3 pr-1.5">
              <span className="flex flex-1 items-center text-[13px] font-medium text-body sm:flex-none">ID integrasi<InfoTip label="ID integrasi">{tips.siteId}</InfoTip></span>
              <code className="order-last min-w-0 basis-full break-all pb-1.5 font-mono text-[13px] text-ink sm:order-none sm:basis-0 sm:flex-1 sm:pb-0">{activeSite.public_id}</code>
              <CopyButton text={activeSite.public_id} label="Salin ID integrasi" iconOnly />
            </div>
            <SnippetView platform={platform} onPlatform={setPlatform} code={header.code} language={header.language} note={header.note} label="skrip header" idPrefix="embed-header-platform" />
          </div> : <div className="space-y-4">
            <p role="status" className="max-w-[75ch] text-[14px] leading-6 text-body">{plansLoaded ? 'Buat ID integrasi untuk menampilkan skrip header, kode tombol checkout, dan tabel harga.' : 'Memuat ID integrasi...'}</p>
            {plansLoaded && <SubmitButton write type="button" onClick={() => void create()} disabled={busy}>{busy ? 'Menyiapkan...' : 'Buat ID integrasi'}</SubmitButton>}
          </div>}
        </StepCard>

        <StepCard id="langkah-tombol" number={2} title="Buat tombol atau tabel harga" locked={!activeSite}>
          {!activeSite ? <p className="text-[14px] text-body">Tersedia setelah ID integrasi dibuat.</p> : <>
            <Tabs items={modeTabs} value={mode} onChange={setMode} label="Jenis pemasangan" variant="segmented" idPrefix="embed-mode" controls="embed-mode-panel" />
            <div id="embed-mode-panel" role="tabpanel" aria-labelledby={`embed-mode-${mode}`} className="mt-6 space-y-6">
              {mode === 'button' ? <>
                <StepSection title="Isi">
                  <div className="grid gap-4 sm:grid-cols-2">
                    {productSelect}
                    <Select id={`embed-plan-${activeSite.id}`} label="Plan" value={selectedPlanId ?? ''} onChange={(event) => setButtonPlanIds((current) => ({ ...current, [activeSite.id]: event.target.value }))} disabled={productPlans.length === 0}>
                      {productPlans.length === 0 && <option value="">Belum ada plan</option>}
                      {productPlans.map((plan) => <option key={plan.id} value={plan.id}>{plan.name}</option>)}
                    </Select>
                  </div>
                  {selectedPlan && <>
                    {selectedPlan.trial_days > 0 && <p className="rounded-[8px] bg-brand/10 px-3 py-2.5 text-[14px] text-ink dark:bg-blue-400/10">Trial gratis {selectedPlan.trial_days} hari. Pelanggan tidak ditagih saat mendaftar.</p>}
                    {compatibleAddOns.length > 0 && <fieldset className="space-y-2">
                      <legend className="flex items-center text-[13px] font-medium text-body">Add-on awal (opsional)<InfoTip label="Add-on awal">{tips.addOns}</InfoTip></legend>
                      {compatibleAddOns.map((addon) => {
                        const chosen = selectedAddOns.find((item) => item.add_on_id === addon.id)
                        return <div key={addon.id} className="flex min-h-11 items-center gap-3">
                          <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-3 text-[14px] text-ink">
                            <input type="checkbox" checked={Boolean(chosen)} onChange={(event) => setButtonAddOns((items) => event.target.checked ? [...items.filter((item) => item.add_on_id !== addon.id), { add_on_id: addon.id, quantity: 1 }] : items.filter((item) => item.add_on_id !== addon.id))} className="size-4 shrink-0 accent-brand" />
                            <span className="min-w-0 flex-1 break-words">{addon.name}</span>
                            <span className="shrink-0 tabular-nums text-body">{formatCurrency(addon.price)}</span>
                          </label>
                          {chosen && <input type="number" min={1} max={100} aria-label={`Jumlah ${addon.name}`} value={chosen.quantity} onChange={(event) => setButtonAddOns((items) => items.map((item) => item.add_on_id === addon.id ? { ...item, quantity: Math.max(1, Math.min(100, Number(event.target.value) || 1)) } : item))} className="doc-field w-20 rounded-[8px] border px-3 py-2 text-[14px]" />}
                        </div>
                      })}
                    </fieldset>}
                    <Input id="embed-coupon" label="Kode kupon awal (opsional)" value={buttonCoupon} maxLength={50} onChange={(event) => setButtonCoupon(event.target.value)}
                      aside={<InfoTip label="Kode kupon awal">{tips.coupon}</InfoTip>} />
                  </>}
                </StepSection>
                <StepSection title="Tampilan" className="doc-line border-t pt-6">
                  <div>
                    <p id="embed-variant-label" className="flex items-center text-[13px] font-medium text-body">Gaya tombol<InfoTip label="Gaya tombol">{tips.buttonStyle}</InfoTip></p>
                    <div className="mt-1"><VariantPicker value={buttonStyle.variant} color={buttonStyle.color} onChange={(variant) => setButtonStyle((style) => ({ ...style, variant }))} /></div>
                  </div>
                  <div className="grid gap-4 sm:grid-cols-2">
                    <Input id="embed-button-label" label="Teks tombol" placeholder={selectedPlan ? `Langganan ${selectedPlan.name}` : 'Langganan'} value={buttonStyle.label} maxLength={BUTTON_LABEL_MAX} onChange={(event) => { const label = event.target.value; setButtonStyle((style) => ({ ...style, label })) }} />
                    {buttonStyle.variant !== 'polos' && <ColorField id="embed-button-color" label="Warna tombol" value={buttonStyle.color} onChange={(color) => setButtonStyle((style) => ({ ...style, color }))} />}
                  </div>
                </StepSection>
              </> : <>
                <StepSection title="Isi">
                  {productSelect}
                  <fieldset>
                    <legend className="text-[13px] font-medium text-body">Plan di tabel</legend>
                    <p className="mt-0.5 text-[13px] text-body">Pilih hingga {MAX_PRICING_PLANS} plan. Kartu tampil sesuai urutan katalog.</p>
                    {pricingCandidates.length ? <ul className="mt-3 space-y-2">
                      {pricingCandidates.map((plan) => {
                        const checked = pricingPlans.some((item) => item.id === plan.id)
                        return <li key={plan.id}><label className={`doc-line flex min-h-11 items-center gap-3 rounded-[8px] border px-3 py-2.5 text-[14px] ${!checked && pricingFull ? 'opacity-60' : 'cursor-pointer hover:bg-canvas'}`}>
                          <input type="checkbox" checked={checked} disabled={!checked && pricingFull} onChange={(event) => togglePricingPlan(plan, event.target.checked)} className="size-4 shrink-0 accent-brand" />
                          <span className="min-w-0 flex-1 break-words font-medium text-ink">{plan.name}</span>
                          <span className="shrink-0 tabular-nums text-body">{formatCurrency(plan.price)} / {periodLabel(plan)}</span>
                        </label></li>
                      })}
                    </ul> : <p className="mt-3 rounded-[8px] bg-paper p-4 text-[14px] text-body">Produk ini belum punya plan yang bisa dijual.</p>}
                  </fieldset>
                  <div>
                    <p className="flex items-center text-[13px] font-medium text-body">Plan unggulan<InfoTip label="Plan unggulan">{tips.highlight}</InfoTip></p>
                    <div className="mt-0.5"><Select id="embed-pricing-highlight" label="Plan unggulan" hideLabel value={highlightPlan?.id ?? ''} onChange={(event) => setPricingHighlight(event.target.value || null)} disabled={pricingPlans.length === 0}>
                      <option value="">Tanpa plan unggulan</option>
                      {pricingPlans.map((plan) => <option key={plan.id} value={plan.id}>{plan.name}</option>)}
                    </Select></div>
                  </div>
                </StepSection>
                <StepSection title="Tampilan" className="doc-line border-t pt-6">
                  <div className="sm:max-w-[calc(50%-8px)]"><ColorField id="embed-pricing-color" label="Warna aksen" value={pricingColor} onChange={setPricingColor} /></div>
                </StepSection>
              </>}
              <div className="doc-line space-y-3 border-t pt-6">
                <h3 className="text-[14px] font-semibold text-ink">{mode === 'button' ? 'Kode tombol' : 'Kode tabel harga'}</h3>
                {mode === 'pricing' && body && <p className="rounded-[8px] bg-brand/10 px-3 py-2.5 text-[14px] text-ink dark:bg-blue-400/10">Harga dan nama plan diambil langsung dari katalog. Jika menambah plan baru, salin ulang kode ini.</p>}
                {body ? <SnippetView platform={platform} onPlatform={setPlatform} code={body.code} language={body.language} note={body.note} label={mode === 'button' ? 'kode tombol checkout' : 'kode tabel harga'} idPrefix="embed-body-platform" />
                  : <p className="rounded-[8px] bg-paper p-4 text-[14px] leading-6 text-body">{mode === 'button' ? 'Belum ada plan yang mendukung checkout kartu. Buat plan aktif di Katalog terlebih dahulu.' : 'Centang minimal satu plan untuk membuat kode tabel harga.'}</p>}
              </div>
            </div>
          </>}
        </StepCard>

        <StepCard id="langkah-periksa" number={3} title="Periksa pemasangan" tip={tips.check} locked={!activeSite}>
          {!activeSite || !summary ? <p className="text-[14px] text-body">Tersedia setelah ID integrasi dibuat.</p> : <div className="space-y-4">
            {editingWebsite ? <form className="space-y-3" onSubmit={(event) => { event.preventDefault(); void saveWebsite(activeSite) }}>
              <Input id="embed-website" label="Domain website" placeholder="https://tokoanda.com" inputMode="url" autoComplete="url" value={websiteDraft ?? activeSite.origin} maxLength={255}
                onChange={(event) => { setWebsiteDraft(event.target.value); setWebsiteError(null) }} aside={<InfoTip label="Domain website">{tips.website}</InfoTip>} />
              <ErrorMessage message={websiteError} />
              <div className="flex flex-wrap gap-2">
                <SubmitButton type="submit" disabled={busy || !(websiteDraft ?? activeSite.origin).trim()}>{busy ? 'Menyimpan...' : 'Simpan domain'}</SubmitButton>
                {activeSite.origin && <button type="button" onClick={() => { setWebsiteDraft(null); setWebsiteError(null) }} className={secondaryButton}>Batal</button>}
              </div>
            </form> : <div className="doc-line flex flex-wrap items-center gap-x-3 gap-y-1 rounded-[8px] border bg-paper py-1.5 pl-3 pr-2">
              <span className="flex flex-1 items-center text-[13px] font-medium text-body sm:flex-none">Domain website<InfoTip label="Domain website">{tips.website}</InfoTip></span>
              <span className="order-last min-w-0 basis-full break-all pb-1.5 text-[14px] font-medium text-ink sm:order-none sm:basis-0 sm:flex-1 sm:pb-0">{activeSite.origin}</span>
              <WriteButton type="button" onClick={() => setWebsiteDraft(activeSite.origin)} className="inline-flex min-h-10 shrink-0 items-center rounded-[8px] px-3 text-[13px] font-semibold text-brand hover:bg-brand/10 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand dark:text-blue-300">Ubah</WriteButton>
            </div>}
            <div role="status" className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
              <StatusStamp tone={summary.tone}>{summary.label}</StatusStamp>
              <p className="min-w-0 basis-full text-[14px] leading-6 text-body sm:basis-0 sm:flex-1">{summary.detail}</p>
            </div>
            <ErrorMessage message={checkError} />
            {activeSite.origin && <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
              <button type="button" onClick={() => void checkNow()} disabled={checking} className={secondaryButton}><RefreshCw size={16} aria-hidden="true" className={checking ? 'motion-safe:animate-spin' : ''} />{checking ? 'Memeriksa...' : 'Periksa sekarang'}</button>
              <span className="text-[13px] text-body">Diperiksa {clockTime(checkedAt)}</span>
            </div>}
          </div>}
        </StepCard>
      </div>

      <aside className="min-w-0 space-y-6 min-[1100px]:sticky min-[1100px]:top-[132px]" aria-label="Preview dan bantuan">
        {activeSite && <GlassPanel className="!p-4 sm:!p-6">
          <h2 className="text-[16px] font-semibold text-ink">Preview {mode === 'button' ? 'tombol' : 'tabel harga'}</h2>
          <div className="mt-4">
            <BrowserFrame origin={activeSite.origin}>
              {mode === 'button' ? <div className="text-center">
                <p className="text-[14px] font-semibold text-slate-900">{selectedPlan?.name ?? 'Pilih plan'}</p>
                {selectedPlan && <p className="mt-1 text-[13px] text-slate-600">{formatCurrency(selectedPlan.price)} / {periodLabel(selectedPlan)}</p>}
                <div className="mx-auto mt-5 max-w-72"><StyledButtonPreview style={buttonStyle} planName={selectedPlan?.name ?? 'plan'} /></div>
              </div> : <PricingPreview plans={pricingPlans} highlight={highlightPlan?.id ?? null} color={pricingColor} />}
            </BrowserFrame>
          </div>
          <p className="mt-3 text-[13px] leading-5 text-body">{previewCaption}</p>
        </GlassPanel>}
        <IntegrationHelp publicId={activeSite?.public_id} />
      </aside>
    </div>

    {activeSite && <GlassPanel className="flex flex-col gap-4 !p-4 sm:flex-row sm:items-center sm:justify-between sm:!p-6">
      <div className="min-w-0">
        <h2 className="text-[16px] font-semibold text-ink">Cabut ID integrasi</h2>
        <p className="mt-1 max-w-[75ch] text-[14px] leading-6 text-body">Semua tombol checkout dan tabel harga yang memakai ID ini akan berhenti membuat pesanan.</p>
      </div>
      <SubmitButton write type="button" variant="dangerOutline" className="shrink-0 self-start sm:self-auto" onClick={() => setRevokeTarget(activeSite)} disabled={busy}><Trash2 size={16} aria-hidden="true" />Cabut ID integrasi</SubmitButton>
    </GlassPanel>}
    <ConfirmDialog open={revokeTarget !== null} onClose={() => setRevokeTarget(null)} onConfirm={() => { if (revokeTarget) void revoke(revokeTarget) }} title="Cabut ID integrasi ini?" description={`Semua tombol checkout yang memakai ID ini akan berhenti membuat pesanan. ${revokeTarget?.public_id ?? ''}`} confirmLabel="Cabut ID integrasi" busy={busy} error={error} />
  </section>
}
