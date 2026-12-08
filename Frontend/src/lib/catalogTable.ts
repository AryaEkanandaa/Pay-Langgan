/**
 * Table views of the catalog: the "Tabel" mode of the catalog overview and the
 * Layanan, Produk, Plan and Add-on pages. The whole catalog is loaded once and
 * searched and paged here, so counts such as "jumlah plan" are always right.
 */
import type { StampTone } from '../components/ui/StatusStamp'
import type { AddOn, Plan, Product, Service } from './api'
import { isArchived } from './catalog'
import { formatCurrency } from './format'

export type CatalogView = 'kartu' | 'tabel'

/** localStorage key for the last view picked on the catalog overview. */
export const CATALOG_VIEW_KEY = 'paylanggan_katalog_tampilan'

/** The view from the URL (?tampilan=), else the last one picked, else cards. */
export function catalogView(param: string | null, stored: string | null): CatalogView {
  if (param === 'tabel' || param === 'kartu') return param
  return stored === 'tabel' ? 'tabel' : 'kartu'
}

export interface CatalogStatus {
  label: string
  tone: StampTone
}

/** Diarsipkan, Nonaktif (a product switched off) or Aktif. */
export function catalogStatus(item: { archived_at?: string | null; status?: string }): CatalogStatus {
  if (isArchived(item)) return { label: 'Diarsipkan', tone: 'muted' }
  if (item.status !== undefined && item.status !== 'active') return { label: 'Nonaktif', tone: 'muted' }
  return { label: 'Aktif', tone: 'paid' }
}

const byName = (a: string, b: string) => a.localeCompare(b, 'id', { sensitivity: 'base' })
/** Live items first, archived ones at the bottom. */
const archivedLast = (a: { archived_at?: string | null }, b: { archived_at?: string | null }) => Number(isArchived(a)) - Number(isArchived(b))

/** "Rp100.000 – Rp300.000", one price, or "Belum ada plan". */
export function priceRange(plans: Pick<Plan, 'price'>[]): string {
  if (plans.length === 0) return 'Belum ada plan'
  const prices = plans.map((plan) => plan.price)
  const low = Math.min(...prices)
  const high = Math.max(...prices)
  return low === high ? formatCurrency(low) : `${formatCurrency(low)} – ${formatCurrency(high)}`
}

export interface ServiceRow {
  service: Service
  /** Products of the service that are not archived. */
  productCount: number
}

export function serviceRows(services: Service[], products: Product[]): ServiceRow[] {
  return [...services]
    .sort((a, b) => byName(a.name, b.name))
    .map((service) => ({
      service,
      productCount: products.filter((product) => product.service_id === service.id && !isArchived(product)).length,
    }))
}

export interface ProductRow {
  product: Product
  service: Service | null
  /** Plans that are not archived. */
  planCount: number
  /** Price range of the plans that are not archived. */
  prices: string
  /** Add-ons attached to the product that are not archived. */
  addOnCount: number
}

export function productRows(services: Service[], products: Product[], plans: Plan[], addOns: AddOn[]): ProductRow[] {
  const serviceById = new Map(services.map((service) => [service.id, service]))
  return products
    .map((product) => {
      const livePlans = plans.filter((plan) => plan.product_id === product.id && !isArchived(plan))
      return {
        product,
        service: serviceById.get(product.service_id) ?? null,
        planCount: livePlans.length,
        prices: priceRange(livePlans),
        addOnCount: addOns.filter((addOn) => !isArchived(addOn) && (addOn.attachments ?? []).some((item) => item.product_id === product.id)).length,
      }
    })
    .sort(
      (a, b) =>
        archivedLast(a.product, b.product) ||
        byName(a.service?.name ?? '', b.service?.name ?? '') ||
        byName(a.product.name, b.product.name),
    )
}

export interface PlanRow {
  plan: Plan
  product: Product | null
}

export function planRows(products: Product[], plans: Plan[]): PlanRow[] {
  const productById = new Map(products.map((product) => [product.id, product]))
  return plans
    .map((plan) => ({ plan, product: productById.get(plan.product_id) ?? null }))
    .sort(
      (a, b) =>
        archivedLast(a.plan, b.plan) ||
        byName(a.product?.name ?? '', b.product?.name ?? '') ||
        a.plan.price - b.plan.price ||
        byName(a.plan.name, b.plan.name),
    )
}

export interface AddOnRow {
  addOn: AddOn
  service: Service | null
  /** Products the add-on is attached to. */
  products: Product[]
}

export function addOnRows(services: Service[], products: Product[], addOns: AddOn[]): AddOnRow[] {
  const serviceById = new Map(services.map((service) => [service.id, service]))
  const productById = new Map(products.map((product) => [product.id, product]))
  return addOns
    .map((addOn) => ({
      addOn,
      service: serviceById.get(addOn.service_id) ?? null,
      products: (addOn.attachments ?? []).flatMap((item) => productById.get(item.product_id) ?? []),
    }))
    .sort(
      (a, b) =>
        archivedLast(a.addOn, b.addOn) ||
        byName(a.service?.name ?? '', b.service?.name ?? '') ||
        byName(a.addOn.name, b.addOn.name),
    )
}

/** Rows where any of the given texts contains the query (case-insensitive). */
export function searchRows<T>(rows: T[], query: string, texts: (row: T) => Array<string | null | undefined>): T[] {
  const needle = query.trim().toLocaleLowerCase('id')
  if (!needle) return rows
  return rows.filter((row) => texts(row).some((text) => text?.toLocaleLowerCase('id').includes(needle)))
}

export interface RowPage<T> {
  items: T[]
  /** The page shown, moved back when the asked one no longer exists (e.g. after a delete). */
  page: number
  totalPages: number
}

export function pageRows<T>(rows: T[], page: number, size: number): RowPage<T> {
  const totalPages = Math.max(1, Math.ceil(rows.length / size))
  const current = Math.min(Math.max(1, page), totalPages)
  return { items: rows.slice((current - 1) * size, current * size), page: current, totalPages }
}
