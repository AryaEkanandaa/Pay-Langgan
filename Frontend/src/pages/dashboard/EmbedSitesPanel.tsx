import { useEffect, useMemo, useState, type CSSProperties } from 'react'
import { ChevronDown, Eye, LifeBuoy, RefreshCw, ShieldCheck, Trash2 } from 'lucide-react'
import CodeBlock from '../../components/ui/CodeBlock'
import CopyButton from '../../components/ui/CopyButton'
import GlassPanel from '../../components/ui/GlassPanel'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import InstallationHelp from '../../components/dashboard/InstallationHelp'
import SubmitButton from '../../components/ui/SubmitButton'
import StatusStamp from '../../components/ui/StatusStamp'
import Tabs from '../../components/ui/Tabs'
import { installSummary, normalizeWebsite } from '../../lib/embedInstall'
import {
  API_BASE_URL, createEmbedSite, listEmbedSites, listPlans, listProducts, listAddOns, revokeEmbedSite, updateEmbedSiteOrigin,
  type EmbedSite, type Plan, type Product, type AddOn, type CheckoutAddOnSelection,
} from '../../lib/api'
import {
  BUTTON_LABEL_MAX, DEFAULT_BUTTON_COLOR, MAX_PRICING_PLANS, bodySnippet, buttonLabel, checkoutCode as buildCheckoutCode, checkoutElement,
  contrastText, cspDirectives, defaultButtonStyle, headerCode as buildHeaderCode, headerSnippet, isHexColor, pricingTableElement, safeColor,
  type ButtonStyle, type ButtonVariant, type SnippetPlatform,
} from '../../lib/embedSnippets'
import { formatCurrency } from '../../lib/format'
import { isSellable } from '../../lib/catalog'
import { useAuth } from '../../context/AuthContext'
import Select from '../../components/ui/Select'
import Input from '../../components/ui/Input'
import ErrorMessage from '../../components/ui/ErrorMessage'
import WriteButton from '../../components/ui/WriteButton'

// Bagian tambahan disembunyikan sementara; aktifkan kembali saat diperlukan.
const SHOW_SUPPLEMENTARY_INTEGRATION_SECTIONS = false

type EmbedMode = 'button' | 'pricing'

const modeTabs = [{ id: 'button', label: 'Tombol per plan' }, { id: 'pricing', label: 'Tabel harga' }] as const
const platformTabs = [{ id: 'html', label: 'HTML' }, { id: 'react', label: 'React' }, { id: 'wordpress', label: 'WordPress' }] as const
const variantOptions: ReadonlyArray<{ id: ButtonVariant; label: string; hint: string }> = [
  { id: 'polos', label: 'Polos', hint: 'Memakai CSS website Anda' },
  { id: 'solid', label: 'Solid', hint: 'Latar berwarna' },
  { id: 'outline', label: 'Garis', hint: 'Garis tepi berwarna' },
]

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

function periodLabel(plan: Plan) {
  return plan.billing_cycle === 'monthly' ? 'bulan' : 'tahun'
}

function colorVars(color: string) {
  return { '--pl-color': safeColor(color), '--pl-on-color': contrastText(color) } as CSSProperties
}

function ColorField({ id, label, value, onChange }: { id: string; label: string; value: string; onChange: (value: string) => void }) {
  const [draft, setDraft] = useState<string | null>(null)
  const text = draft ?? value
  return <div>
    <label htmlFor={`${id}-hex`} className="text-[13px] font-medium text-body">{label}</label>
    <div className="mt-1.5 flex items-center gap-2">
      <input type="color" aria-label={`${label}, pemilih warna`} value={safeColor(value)} onChange={(event) => { setDraft(null); onChange(event.target.value) }}
        className="h-[42px] w-12 shrink-0 cursor-pointer rounded-[8px] border border-border bg-transparent p-1" />
      <input id={`${id}-hex`} value={text} maxLength={7} spellCheck={false} autoComplete="off"
        onChange={(event) => { const next = event.target.value.trim(); setDraft(next); if (isHexColor(next)) onChange(next.toLowerCase()) }}
        onBlur={() => setDraft(null)} aria-invalid={draft !== null && !isHexColor(draft)}
        className="doc-field w-full min-w-0 rounded-[8px] border px-3.5 py-2.5 font-mono text-[14px] outline-none transition-colors" />
    </div>
    {draft !== null && !isHexColor(draft) && <p className="mt-1 text-[12px] text-red-600 dark:text-red-300">Gunakan format hex, misalnya #3155f5.</p>}
  </div>
}

function SnippetView({ platform, onPlatform, code, language, note, label, idPrefix }: {
  platform: SnippetPlatform; onPlatform: (value: SnippetPlatform) => void; code: string; language: string; note: string; label: string; idPrefix: string
}) {
  return <div className="space-y-3">
    <Tabs items={platformTabs} value={platform} onChange={onPlatform} label={`Platform ${label}`} variant="segmented" idPrefix={idPrefix} />
    <p className="text-[12px] leading-5 text-body">{note}</p>
    <CodeBlock code={code} language={language} label={label} />
  </div>
}

/** Tombol seperti yang dibuat paylanggan.js untuk data-pl-style. */
function StyledButtonPreview({ style, planName }: { style: ButtonStyle; planName: string }) {
  const text = buttonLabel(style, planName)
  if (style.variant === 'polos') {
    return <button type="button" aria-disabled="true" className="min-h-11 w-full rounded-[8px] border border-slate-300 bg-slate-100 px-4 text-[14px] font-medium text-slate-700">{text}</button>
  }
  const outline = style.variant === 'outline'
  return <button type="button" aria-disabled="true" style={colorVars(style.color)}
    className={`min-h-11 w-full rounded-[8px] border-2 border-[var(--pl-color)] px-5 text-[15px] font-semibold ${outline ? 'bg-transparent text-[var(--pl-color)]' : 'bg-[var(--pl-color)] text-[var(--pl-on-color)]'}`}>{text}</button>
}

/** Kartu harga yang meniru tampilan [data-pl-pricing] dari paylanggan.js. */
function PricingPreview({ plans, highlight, color }: { plans: Plan[]; highlight: string | null; color: string }) {
  if (!plans.length) return <p className="p-4 text-center text-[13px] text-slate-500">Paket belum tersedia.</p>
  return <div role="list" aria-label="Preview tabel harga" style={colorVars(color)} className="grid gap-3 [grid-template-columns:repeat(auto-fit,minmax(min(100%,200px),1fr))]">
    {plans.map((plan) => {
      const popular = plan.id === highlight
      return <div role="listitem" key={plan.id} className={`flex min-w-0 flex-col gap-2.5 rounded-xl bg-white p-4 text-left ${popular ? 'border-2 border-[var(--pl-color)] shadow-[0_14px_36px_rgba(15,23,42,.12)]' : 'border border-slate-200 shadow-sm'}`}>
        <div className="flex min-h-6 flex-wrap gap-1.5">
          {popular && <span className="inline-flex items-center rounded-full bg-[var(--pl-color)] px-2.5 py-0.5 text-[12px] font-semibold text-[var(--pl-on-color)]">Paling populer</span>}
          {plan.trial_days > 0 && <span className="inline-flex items-center rounded-full bg-slate-100 px-2.5 py-0.5 text-[12px] font-semibold text-slate-700">Trial {plan.trial_days} hari</span>}
        </div>
        <p className="break-words text-[15px] font-semibold text-slate-900">{plan.name}</p>
        <p className="text-[24px] font-bold leading-tight tracking-tight text-slate-900">{formatCurrency(plan.price)}<span className="ml-1 text-[13px] font-medium tracking-normal text-slate-500">/ {periodLabel(plan)}</span></p>
        <span aria-hidden="true" className={`mt-auto flex min-h-10 items-center justify-center rounded-[8px] border-2 border-[var(--pl-color)] text-[14px] font-semibold ${popular ? 'bg-[var(--pl-color)] text-[var(--pl-on-color)]' : 'text-[var(--pl-color)]'}`}>Langganan</span>
      </div>
    })}
  </div>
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
    setChecking(true); setCheckError(null)
    try {
      setSites(await listEmbedSites(token))
      setCheckedAt(new Date())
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
  const checkoutCode = buttonOptions ? buildCheckoutCode(buttonOptions) : ''
  const bodyElement = mode === 'button'
    ? (buttonOptions ? checkoutElement(buttonOptions) : null)
    : (pricingPlans.length ? pricingTableElement(pricingPlans.map((plan) => plan.public_id), { highlight: highlightPlan?.public_id, color: pricingColor }) : null)
  const header = headerSnippet(platform, headerCode)
  const body = bodyElement ? bodySnippet(platform, bodyElement) : null
  const period = selectedPlan?.billing_cycle === 'monthly' ? 'Bulanan' : 'Tahunan'
  const csp = cspDirectives(window.location.origin, API_BASE_URL)

  const productSelect = activeSite && <Select id={`embed-product-${activeSite.id}`} label="Produk" value={selectedProductId ?? ''} onChange={(event) => chooseProduct(event.target.value)} disabled={allowedProducts.length === 0}>
    {allowedProducts.length === 0 && <option value="">Belum ada produk</option>}
    {allowedProducts.map((product) => <option key={product.id} value={product.id}>{product.name}</option>)}
  </Select>

  return <section aria-label="Instalasi skrip drop-in" className="space-y-6">
    <ErrorMessage message={error} className="rounded-xl bg-red-50 p-4 dark:bg-red-950/40" />
    <div className="grid items-start gap-6 min-[1100px]:grid-cols-[minmax(0,1fr)_400px]">
        <div className="min-w-0 space-y-6">
        {activeSite ? <>
        <div className="relative space-y-6">
          <div className="relative"><div aria-hidden="true" className="absolute left-8 top-8 h-[calc(100%+24px)] w-0.5 bg-brand/70 sm:left-10 sm:top-10" /><GlassPanel className="relative !p-4 sm:!p-6">
            <div className="mb-4 flex items-start gap-4"><span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-brand text-[14px] font-bold text-white">1</span><div><h2 className="text-[16px] font-semibold text-ink">Skrip header</h2><p className="mt-1 text-[13px] leading-6 text-body">Pasang satu kali di halaman yang menjual langganan. Skrip yang sama dipakai untuk tombol dan tabel harga.</p></div></div>
            <SnippetView platform={platform} onPlatform={setPlatform} code={header.code} language={header.language} note={header.note} label="skrip header" idPrefix="embed-header-platform" />
          </GlassPanel></div>
          <GlassPanel className="relative !p-4 sm:!p-6">
            <div className="mb-4 flex items-start gap-4"><span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-brand text-[14px] font-bold text-white">2</span><div><h2 className="text-[16px] font-semibold text-ink">Pilih jenis pemasangan</h2><p className="mt-1 text-[13px] leading-6 text-body">Tombol untuk satu plan, atau tabel harga yang menampilkan beberapa plan sekaligus.</p></div></div>
            <Tabs items={modeTabs} value={mode} onChange={setMode} label="Jenis pemasangan" variant="segmented" idPrefix="embed-mode" controls="embed-mode-panel" />
            <div id="embed-mode-panel" role="tabpanel" aria-labelledby={`embed-mode-${mode}`} className="mt-5 space-y-5">
            {mode === 'button' ? <>
              <div className="grid gap-4 sm:grid-cols-2">
                {productSelect}
                <Select id={`embed-plan-${activeSite.id}`} label="Plan" value={selectedPlanId ?? ''} onChange={(event) => setButtonPlanIds((current) => ({ ...current, [activeSite.id]: event.target.value }))} disabled={productPlans.length === 0}>
                  {productPlans.length === 0 && <option value="">Belum ada plan</option>}
                  {productPlans.map((plan) => <option key={plan.id} value={plan.id}>{plan.name}</option>)}
                </Select>
              </div>
              {selectedPlan && <div className="space-y-4">
                {selectedPlan.trial_days > 0 && <p className="rounded-xl bg-brand/10 p-3 text-sm text-ink">Trial gratis {selectedPlan.trial_days} hari. Pelanggan tidak ditagih saat mendaftar.</p>}
                {compatibleAddOns.length > 0 && <fieldset className="space-y-3"><legend className="mb-2 text-sm font-semibold text-ink">Add-on awal (opsional)</legend>{compatibleAddOns.map((addon) => {
                  const chosen = selectedAddOns.find((item) => item.add_on_id === addon.id)
                  return <div key={addon.id} className="flex items-center gap-3"><label className="flex min-w-0 flex-1 items-center gap-3 text-sm text-ink"><input type="checkbox" checked={Boolean(chosen)} onChange={(event) => setButtonAddOns((items) => event.target.checked ? [...items.filter((item) => item.add_on_id !== addon.id), { add_on_id: addon.id, quantity: 1 }] : items.filter((item) => item.add_on_id !== addon.id))} className="size-4 accent-brand" />{addon.name} · {formatCurrency(addon.price)}</label>{chosen && <input type="number" min={1} max={100} aria-label={`Jumlah ${addon.name}`} value={chosen.quantity} onChange={(event) => setButtonAddOns((items) => items.map((item) => item.add_on_id === addon.id ? { ...item, quantity: Math.max(1, Math.min(100, Number(event.target.value) || 1)) } : item))} className="w-20 rounded-lg border border-border bg-transparent px-3 py-2 text-sm text-ink" />}</div>
                })}</fieldset>}
                <Input id="embed-coupon" label="Kode kupon awal (opsional)" value={buttonCoupon} maxLength={50} onChange={(event) => setButtonCoupon(event.target.value)} />
                <p className="text-xs text-body">Pelanggan dapat menyesuaikan add-on dan kupon di langkah Paket. Total akhir diperiksa oleh backend.</p>
              </div>}
              <fieldset className="space-y-4 border-t border-border pt-5">
                <legend className="text-[14px] font-semibold text-ink">Gaya tombol</legend>
                <div role="radiogroup" aria-label="Varian tombol" className="grid gap-2 sm:grid-cols-3">
                  {variantOptions.map((option) => {
                    const checked = buttonStyle.variant === option.id
                    return <label key={option.id} className={`flex cursor-pointer flex-col rounded-[8px] border px-3 py-2.5 transition-colors focus-within:outline focus-within:outline-2 focus-within:outline-brand ${checked ? 'border-brand bg-brand/10' : 'border-border hover:bg-canvas dark:hover:bg-white/5'}`}>
                      <input type="radio" name="embed-button-variant" value={option.id} checked={checked} onChange={() => setButtonStyle((style) => ({ ...style, variant: option.id }))} className="sr-only" />
                      <span className="text-[13px] font-semibold text-ink">{option.label}</span>
                      <span className="text-[12px] text-body">{option.hint}</span>
                    </label>
                  })}
                </div>
                <div className="grid gap-4 sm:grid-cols-2">
                  <Input id="embed-button-label" label="Teks tombol" placeholder={selectedPlan ? `Langganan ${selectedPlan.name}` : 'Langganan'} value={buttonStyle.label} maxLength={BUTTON_LABEL_MAX} onChange={(event) => { const label = event.target.value; setButtonStyle((style) => ({ ...style, label })) }} />
                  {buttonStyle.variant !== 'polos' && <ColorField id="embed-button-color" label="Warna tombol" value={buttonStyle.color} onChange={(color) => setButtonStyle((style) => ({ ...style, color }))} />}
                </div>
                {buttonStyle.variant === 'polos' && <p className="text-[12px] leading-5 text-body">Tombol tanpa gaya bawaan, sama seperti pemasangan sebelumnya. Atur tampilannya dengan CSS website Anda.</p>}
              </fieldset>
              <dl className="flex flex-wrap gap-3 text-[12px] text-body">{[['Jenis checkout', 'Langganan'], ['Mata uang', 'IDR'], ['Periode', selectedPlan ? period : '-']].map(([label, value]) => <div key={label} className="rounded-lg border border-border bg-paper px-3 py-2"><dt className="text-[11px]">{label}</dt><dd className="mt-1 font-semibold text-ink">{value}</dd></div>)}</dl>
            </> : <>
              <div className="grid gap-4 sm:grid-cols-2">
                {productSelect}
                <ColorField id="embed-pricing-color" label="Warna aksen" value={pricingColor} onChange={setPricingColor} />
              </div>
              <fieldset>
                <legend className="text-[14px] font-semibold text-ink">Plan di tabel</legend>
                <p className="mt-1 text-[12px] text-body">Pilih hingga {MAX_PRICING_PLANS} plan. Kartu tampil sesuai urutan katalog.</p>
                {pricingCandidates.length ? <ul className="mt-3 space-y-2">
                  {pricingCandidates.map((plan) => {
                    const checked = pricingPlans.some((item) => item.id === plan.id)
                    return <li key={plan.id}><label className={`flex items-center gap-3 rounded-[8px] border border-border px-3 py-2.5 text-[13px] ${!checked && pricingFull ? 'opacity-60' : 'cursor-pointer hover:bg-canvas dark:hover:bg-white/5'}`}>
                      <input type="checkbox" checked={checked} disabled={!checked && pricingFull} onChange={(event) => togglePricingPlan(plan, event.target.checked)} className="size-4 accent-brand" />
                      <span className="min-w-0 flex-1 font-medium text-ink">{plan.name}</span>
                      <span className="shrink-0 text-body">{formatCurrency(plan.price)} / {periodLabel(plan)}</span>
                    </label></li>
                  })}
                </ul> : <p className="mt-3 rounded-xl bg-paper p-4 text-[13px] text-body">Produk ini belum punya plan yang bisa dijual.</p>}
              </fieldset>
              <Select id="embed-pricing-highlight" label="Plan unggulan" value={highlightPlan?.id ?? ''} onChange={(event) => setPricingHighlight(event.target.value || null)} disabled={pricingPlans.length === 0}>
                <option value="">Tanpa plan unggulan</option>
                {pricingPlans.map((plan) => <option key={plan.id} value={plan.id}>{plan.name}</option>)}
              </Select>
              <p className="rounded-xl bg-brand/10 p-3 text-[13px] leading-6 text-ink">Harga dan nama plan diambil langsung dari katalog. Jika menambah plan baru, salin ulang kode ini.</p>
            </>}
            {body ? <SnippetView platform={platform} onPlatform={setPlatform} code={body.code} language={body.language} note={body.note} label={mode === 'button' ? 'kode tombol checkout' : 'kode tabel harga'} idPrefix="embed-body-platform" />
              : <p className="rounded-xl bg-paper p-4 text-[13px] leading-6 text-body">{mode === 'button' ? 'Belum ada plan yang mendukung checkout kartu. Buat plan aktif di Katalog terlebih dahulu.' : 'Centang minimal satu plan untuk membuat kode tabel harga.'}</p>}
            </div>
          </GlassPanel>
        </div>
        {SHOW_SUPPLEMENTARY_INTEGRATION_SECTIONS && <GlassPanel>
          <h2 className="text-[16px] font-semibold text-ink">Portal pelanggan</h2>
          <p className="my-3 text-[13px] leading-6 text-body">Pelanggan masuk melalui tautan email untuk melihat langganan, invoice, dan melanjutkan pembayaran. Gunakan skrip header yang sama, lalu pasang tombol ini di website Anda.</p>
          <CodeBlock code={'<button data-pl-portal>Kelola langganan saya</button>'} label="tombol portal pelanggan" />
          <a className="mt-4 inline-flex rounded text-[13px] font-semibold text-brand focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand dark:text-blue-300" href={`/portal/${encodeURIComponent(activeSite.public_id)}`} target="_blank" rel="noopener noreferrer">Buka portal pelanggan →</a>
        </GlassPanel>}
        <GlassPanel className="!p-0">
          <details className="group">
            <summary className="flex cursor-pointer list-none items-center justify-between gap-3 rounded-xl p-4 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand sm:p-6 [&::-webkit-details-marker]:hidden">
              <span className="flex items-center gap-2 text-[16px] font-semibold text-ink"><ShieldCheck size={18} aria-hidden="true" />Panduan CSP dan pemecahan masalah</span>
              <ChevronDown size={18} aria-hidden="true" className="shrink-0 text-body transition-transform group-open:rotate-180" />
            </summary>
            <div className="space-y-4 px-4 pb-4 text-[13px] leading-6 text-body sm:px-6 sm:pb-6">
              <p>Jika website Anda memakai Content-Security-Policy, tambahkan sumber berikut ke direktif yang sudah ada.</p>
              <CodeBlock code={csp} language="CSP" label="direktif CSP" />
              <ul className="list-disc space-y-2 pl-5">
                <li>Jika halaman penjualan dimuat di dalam <code>iframe</code> ber-<code>sandbox</code>, sertakan <code>allow-scripts</code>, <code>allow-same-origin</code>, <code>allow-popups</code>, dan <code>allow-top-navigation</code>.</li>
                <li>Tombol tidak membuka pembayaran: pastikan skrip header ada di halaman yang sama dan ID integrasi belum dicabut.</li>
                <li>Tabel harga menampilkan "Paket belum tersedia.": periksa bahwa plan masih aktif dan dapat dijual. Plan yang gagal dimuat tidak ditampilkan.</li>
                <li>Lihat pesan galat di console browser dengan kode berikut.</li>
              </ul>
              <CodeBlock code={"document.addEventListener('paylanggan:error', (event) => {\n  console.warn('PayLanggan:', event.detail.message)\n})"} language="JS" label="pemantau galat" />
            </div>
          </details>
        </GlassPanel>
        </> : <GlassPanel><h2 className="text-[16px] font-semibold text-ink">Skrip drop-in</h2><p className="mt-2 text-[13px] leading-6 text-body">Buat ID integrasi untuk menampilkan skrip header, kode tombol checkout, dan tabel harga.</p></GlassPanel>}
          {activeSite && (
      <GlassPanel className="space-y-4">
        <div><h2 className="flex items-center gap-2 text-[16px] font-semibold text-ink"><Trash2 size={18} aria-hidden="true" />Cabut ID integrasi</h2><p className="mt-3 text-[13px] leading-6 text-body">Semua tombol checkout dan tabel harga yang memakai ID ini akan berhenti membuat pesanan.</p></div>
        <SubmitButton write type="button" variant="dangerOutline" onClick={() => setRevokeTarget(activeSite)} disabled={busy}><Trash2 size={16} aria-hidden="true" />Cabut</SubmitButton>
      </GlassPanel>
          )}
        </div>
        <aside className="min-w-0 space-y-6 min-[1100px]:sticky min-[1100px]:top-6" aria-label="ID integrasi dan preview">
    <GlassPanel>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-3"><p className="text-[13px] font-semibold text-ink">ID integrasi bisnis</p>{activeSite && <StatusStamp tone="paid">Aktif</StatusStamp>}</div>
          {activeSite ? <div className="mt-2 flex items-center gap-3"><code className="min-w-0 flex-1 break-all font-mono text-[13px] text-ink">{activeSite.public_id}</code><CopyButton text={activeSite.public_id} label="Salin ID integrasi bisnis" iconOnly /></div> : <p role="status" className="mt-2 text-[13px] text-body">{plansLoaded ? 'Buat ID integrasi untuk menampilkan skrip header dan kode tombol checkout.' : 'Memuat ID integrasi...'}</p>}
        </div>
        {!activeSite && <SubmitButton write type="button" onClick={() => void create()} disabled={busy || !plansLoaded}>{busy ? 'Menyiapkan...' : 'Buat ID integrasi'}</SubmitButton>}
      </div>
      <p className="mt-3 text-[12px] leading-5 text-body">Gunakan satu ID integrasi untuk memasang tombol checkout dan tabel harga pada halaman penjualan Anda.</p>
    </GlassPanel>
    {activeSite && (() => {
      const summary = installSummary(activeSite, checkedAt)
      const editing = websiteDraft !== null || !activeSite.origin
      return <GlassPanel>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-[16px] font-semibold text-ink">Status pemasangan</h2>
          <StatusStamp tone={summary.tone}>{summary.label}</StatusStamp>
        </div>
        <p role="status" className="mt-2 text-[13px] leading-6 text-body">{summary.detail}</p>
        {editing ? <form className="mt-4 space-y-3" onSubmit={(event) => { event.preventDefault(); void saveWebsite(activeSite) }}>
          <Input id="embed-website" label="Domain website" placeholder="https://tokoanda.com" inputMode="url" autoComplete="url" value={websiteDraft ?? activeSite.origin} maxLength={255}
            onChange={(event) => { setWebsiteDraft(event.target.value); setWebsiteError(null) }} />
          <ErrorMessage message={websiteError} />
          <p className="text-[12px] leading-5 text-body">Hanya halaman di domain ini yang dihitung sebagai pemasangan.</p>
          <div className="flex flex-wrap gap-2">
            <SubmitButton type="submit" disabled={busy || !(websiteDraft ?? activeSite.origin).trim()}>{busy ? 'Menyimpan...' : 'Simpan domain'}</SubmitButton>
            {activeSite.origin && <button type="button" onClick={() => { setWebsiteDraft(null); setWebsiteError(null) }} className="doc-line h-10 rounded-[8px] border px-4 text-[14px] font-semibold text-ink transition-colors hover:bg-canvas focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand dark:hover:bg-white/10">Batal</button>}
          </div>
        </form> : <div className="mt-4 flex items-center justify-between gap-3 rounded-[8px] border border-border bg-paper px-3 py-2">
          <div className="min-w-0"><p className="text-[11px] text-body">Domain website</p><p className="break-all text-[13px] font-medium text-ink">{activeSite.origin}</p></div>
          <WriteButton type="button" onClick={() => setWebsiteDraft(activeSite.origin)} className="shrink-0 rounded text-[13px] font-semibold text-brand hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand dark:text-blue-300">Ubah</WriteButton>
        </div>}
        <ErrorMessage message={checkError} className="mt-3" />
        {activeSite.origin && <button type="button" onClick={() => void checkNow()} disabled={checking} className="doc-line mt-4 inline-flex h-10 items-center gap-2 rounded-[8px] border px-4 text-[14px] font-semibold text-ink transition-colors hover:bg-canvas focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand disabled:opacity-50 dark:hover:bg-white/10"><RefreshCw size={16} aria-hidden="true" className={checking ? 'animate-spin' : ''} />{checking ? 'Memeriksa...' : 'Periksa sekarang'}</button>}
      </GlassPanel>
    })()}
          <GlassPanel>
            <h2 className="flex items-center gap-2 text-[16px] font-semibold text-ink"><Eye size={18} aria-hidden="true" />Preview {mode === 'button' ? 'tombol' : 'tabel harga'}</h2>
            <div className="mt-4 rounded-xl border border-slate-200 bg-slate-50 p-4 dark:border-slate-700" aria-live="polite">
              {mode === 'button' ? <div className="rounded-xl bg-white p-5 text-center shadow-sm">
                <p className="text-[14px] font-semibold text-slate-900">{selectedPlan?.name ?? 'Pilih plan'}</p>
                {selectedPlan && <p className="mt-1 text-[13px] text-slate-500">{formatCurrency(selectedPlan.price)} / {periodLabel(selectedPlan)}</p>}
                <div className="mt-5"><StyledButtonPreview style={buttonStyle} planName={selectedPlan?.name ?? 'plan'} /></div>
              </div> : <PricingPreview plans={pricingPlans} highlight={highlightPlan?.id ?? null} color={pricingColor} />}
            </div>
            <p className="mt-3 text-[12px] leading-5 text-body">{mode === 'button' ? (buttonStyle.variant === 'polos' ? 'Tombol polos mengikuti CSS website Anda; preview ini hanya gambaran.' : 'Preview tampilan tombol. Tidak membuat pesanan.') : 'Contoh dari data katalog. Di website, harga diambil saat halaman dibuka.'}</p>
          </GlassPanel>
          {SHOW_SUPPLEMENTARY_INTEGRATION_SECTIONS && <>
          <InstallationHelp headerCode={headerCode} checkoutCode={checkoutCode} />
          <GlassPanel>
            <h2 className="flex items-center gap-2 text-[16px] font-semibold text-ink"><LifeBuoy size={18} aria-hidden="true" />Butuh bantuan?</h2>
            <p className="mt-3 text-[13px] leading-6 text-body">Harga dan informasi plan mengikuti data katalog PayLanggan. Tambahkan tombol lain untuk setiap plan yang ingin dijual.</p>
            {/* TODO: Replace placeholders with published documentation and support URLs. */}
            <div className="mt-4 flex flex-wrap gap-4 text-[13px] font-semibold text-brand dark:text-blue-300"><a href="#dokumentasi-drop-in" onClick={(event) => event.preventDefault()} className="rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand">Dokumentasi (segera)</a><a href="#dukungan-paylanggan" onClick={(event) => event.preventDefault()} className="rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand">Kontak dukungan (segera)</a></div>
          </GlassPanel>
          </>}
        </aside>
      </div>
    <ConfirmDialog open={revokeTarget !== null} onClose={() => setRevokeTarget(null)} onConfirm={() => { if (revokeTarget) void revoke(revokeTarget) }} title="Cabut ID integrasi ini?" description={`Semua tombol checkout yang memakai ID ini akan berhenti membuat pesanan. ${revokeTarget?.public_id ?? ''}`} confirmLabel="Cabut ID integrasi" busy={busy} error={error} />
  </section>
}
