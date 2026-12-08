// Kode pemasangan skrip drop-in (paylanggan.js) yang disalin pemilik
// website dari dashboard: skrip header, tombol checkout, dan tabel harga,
// dalam bentuk HTML, JSX (React), atau langkah WordPress.

export type ButtonVariant = 'solid' | 'outline' | 'polos'

export interface ButtonStyle {
  /** polos: tanpa atribut gaya; pemilik web memakai CSS sendiri. */
  variant: ButtonVariant
  color: string
  /** Teks tombol; kosong berarti "Langganan {plan}". */
  label: string
}

export type SnippetPlatform = 'html' | 'react' | 'wordpress'

export interface Snippet {
  language: string
  code: string
  note: string
}

export interface CheckoutButtonOptions {
  planPublicId: string
  planName: string
  addOns?: ReadonlyArray<{ add_on_id: string; quantity: number }>
  coupon?: string
  style?: ButtonStyle
}

export interface PricingTableOptions {
  highlight?: string | null
  color?: string
}

/** Satu elemen kode: nama tag, atribut (true = atribut tanpa nilai), dan teks. */
export interface SnippetElement {
  tag: 'button' | 'div'
  attrs: ReadonlyArray<readonly [string, string | true]>
  text?: string
}

export const DEFAULT_BUTTON_COLOR = '#3155f5'
export const MAX_PRICING_PLANS = 6
export const BUTTON_LABEL_MAX = 60

export const defaultButtonStyle: ButtonStyle = { variant: 'polos', color: DEFAULT_BUTTON_COLOR, label: '' }

const htmlEscapes: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }

export function escapeHtml(value: string) {
  return value.replace(/[&<>"']/g, (char) => htmlEscapes[char] ?? char)
}

/** Hanya warna hex #rgb atau #rrggbb; sama dengan yang diterima paylanggan.js. */
export function isHexColor(value: string) {
  return /^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i.test(value.trim())
}

/** Warna hex huruf kecil, atau `fallback` bila tidak valid. */
export function safeColor(value: string | undefined, fallback = DEFAULT_BUTTON_COLOR) {
  const color = (value ?? '').trim()
  return isHexColor(color) ? color.toLowerCase() : fallback
}

export function buttonLabel(style: ButtonStyle | undefined, planName: string) {
  const label = (style?.label ?? '').trim().slice(0, BUTTON_LABEL_MAX)
  return label || `Langganan ${planName}`
}

export function headerCode(scriptOrigin: string, sitePublicId: string, apiUrl: string) {
  return `<script
  src="${escapeHtml(scriptOrigin)}/paylanggan.js"
  data-pl-site="${escapeHtml(sitePublicId)}"
  data-pl-api-url="${escapeHtml(apiUrl)}">
</script>`
}

export function checkoutElement(options: CheckoutButtonOptions): SnippetElement {
  const attrs: Array<readonly [string, string | true]> = [['data-pl-checkout', true], ['data-pl-plan', options.planPublicId]]
  if (options.addOns?.length) attrs.push(['data-pl-add-ons', JSON.stringify(options.addOns)])
  const coupon = options.coupon?.trim()
  if (coupon) attrs.push(['data-pl-coupon', coupon])
  if (options.style && options.style.variant !== 'polos') {
    attrs.push(['data-pl-style', options.style.variant])
    attrs.push(['data-pl-color', safeColor(options.style.color)])
  }
  return { tag: 'button', attrs, text: buttonLabel(options.style, options.planName) }
}

/** ID plan unik, paling banyak MAX_PRICING_PLANS, sesuai urutan. */
export function pricingPlanIds(planIds: ReadonlyArray<string>) {
  return [...new Set(planIds.map((id) => id.trim()).filter(Boolean))].slice(0, MAX_PRICING_PLANS)
}

export function pricingTableElement(planIds: ReadonlyArray<string>, options: PricingTableOptions = {}): SnippetElement {
  const ids = pricingPlanIds(planIds)
  const attrs: Array<readonly [string, string | true]> = [['data-pl-pricing', true], ['data-pl-plans', ids.join(',')]]
  if (options.highlight && ids.includes(options.highlight)) attrs.push(['data-pl-highlight', options.highlight])
  attrs.push(['data-pl-color', safeColor(options.color)])
  return { tag: 'div', attrs }
}

export function elementHtml(element: SnippetElement) {
  const attrs = element.attrs.map(([name, value]) => value === true ? `\n  ${name}` : `\n  ${name}="${escapeHtml(value)}"`).join('')
  if (element.tag === 'div' && !element.text) return `<div${attrs.replace(/\n {2}/g, ' ')}></div>`
  return `<${element.tag}${attrs}>\n  ${escapeHtml(element.text ?? '')}\n</${element.tag}>`
}

// Di JSX, teks dalam string literal tetap dibaca sebagai entitas HTML, jadi
// nilai atribut ditulis sebagai ekspresi {'...'} bila berisi karakter khusus.
function jsxValue(value: string) {
  if (!/["'{}<>&\\]/.test(value)) return `"${value}"`
  return `{${JSON.stringify(value)}}`
}

function jsxText(value: string) {
  return /[{}<>&]/.test(value) ? `{${JSON.stringify(value)}}` : value
}

export function elementJsx(element: SnippetElement) {
  const attrs = element.attrs.map(([name, value]) => `\n  ${name}=${value === true ? '""' : jsxValue(value)}`).join('')
  if (element.tag === 'div' && !element.text) return `<div${attrs.replace(/\n {2}/g, ' ')} />`
  return `<${element.tag}${element.tag === 'button' ? '\n  type="button"' : ''}${attrs}>\n  ${jsxText(element.text ?? '')}\n</${element.tag}>`
}

export function checkoutCode(options: CheckoutButtonOptions) {
  return elementHtml(checkoutElement(options))
}

export function pricingTableCode(planIds: ReadonlyArray<string>, options: PricingTableOptions = {}) {
  return elementHtml(pricingTableElement(planIds, options))
}

export function headerSnippet(platform: SnippetPlatform, header: string): Snippet {
  if (platform === 'react') return {
    language: 'HTML',
    code: `<!-- index.html, di dalam <head> -->\n${header}`,
    note: 'Pasang di index.html aplikasi (Vite: index.html di root, Create React App: public/index.html), bukan di dalam komponen. Skrip cukup dimuat sekali.',
  }
  if (platform === 'wordpress') return {
    language: 'HTML',
    code: header,
    note: 'Tambahkan lewat pengaturan header tema (Tampilan → Editor Tema → header.php) atau plugin penyisip kode seperti WPCode, pada bagian Header.',
  }
  return { language: 'HTML', code: header, note: 'Tempel di dalam <head> setiap halaman yang menjual langganan.' }
}

export function bodySnippet(platform: SnippetPlatform, element: SnippetElement): Snippet {
  if (platform === 'react') return {
    language: 'JSX',
    code: elementJsx(element),
    note: 'Letakkan di komponen halaman harga. Atribut data-* aman di JSX, dan elemen yang muncul setelah skrip dimuat tetap dikenali.',
  }
  if (platform === 'wordpress') return {
    language: 'HTML',
    code: elementHtml(element),
    note: 'Di editor halaman, tambahkan blok "HTML Khusus" (Custom HTML), lalu tempel kode ini.',
  }
  return { language: 'HTML', code: elementHtml(element), note: 'Tempel di halaman penjualan, di tempat tombol atau tabel harga ingin tampil.' }
}

function originOf(value: string) {
  try {
    const url = new URL(value)
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.origin : null
  } catch { return null }
}

/** Direktif CSP yang perlu ditambahkan website pemasang agar skrip berjalan. */
export function cspDirectives(checkoutOrigin: string, apiUrl: string) {
  const checkout = originOf(checkoutOrigin)
  const api = originOf(apiUrl)
  // Skrip memuat file dan membuka iframe checkout dari asal skrip, lalu
  // memanggil API (harga plan, status pesanan, ping pemasangan).
  return [
    `script-src ${checkout ?? checkoutOrigin}`,
    `frame-src ${checkout ?? checkoutOrigin}`,
    `connect-src ${api ?? apiUrl}`,
  ].join(';\n') + ';'
}

/** Warna teks (putih atau gelap) dengan kontras tertinggi di atas `hex`; sama dengan paylanggan.js. */
export function contrastText(hex: string) {
  const color = safeColor(hex)
  const full = color.length === 4 ? `#${color[1]}${color[1]}${color[2]}${color[2]}${color[3]}${color[3]}` : color
  const [r, g, b] = [1, 3, 5].map((index) => {
    const value = parseInt(full.slice(index, index + 2), 16) / 255
    return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  })
  const luminance = 0.2126 * r + 0.7152 * g + 0.0722 * b
  return 1.05 / (luminance + 0.05) >= (luminance + 0.05) / 0.0603 ? '#ffffff' : '#111827'
}
