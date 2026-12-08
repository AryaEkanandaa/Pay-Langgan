/**
 * Catalog organised the way people sell: a service groups products and owns a
 * set of add-ons; each product has its own plans and offers some of the
 * service's add-ons (mandatory, recommended or optional). Pure helpers for the
 * catalog page, the subscription form and the one-step "Buat produk" form.
 */
import type { AddOn, AddOnAttachmentKind, Plan, Product, Service } from './api'
import { priceError } from './money'

export interface AttachedAddOn {
  addOn: AddOn
  attachment: AddOnAttachmentKind
}

export interface CatalogProduct {
  product: Product
  plans: Plan[]
  /** Add-ons offered on this product, mandatory first. */
  addOns: AttachedAddOn[]
}

export interface CatalogGroup {
  service: Service
  products: CatalogProduct[]
  /** Every add-on of the service, whether or not a product offers it. */
  addOns: AddOn[]
}

/**
 * The billing cycles plans and add-ons can have; the backend and the database
 * accept only these. The first is the default.
 */
export const billingCycles = ['monthly', 'yearly'] as const

export const attachmentLabels: Record<AddOnAttachmentKind, string> = {
  mandatory: 'Wajib',
  recommended: 'Disarankan',
  optional: 'Opsional',
}

export const attachmentHints: Record<AddOnAttachmentKind, string> = {
  mandatory: 'Selalu ikut di setiap langganan baru dan di checkout.',
  recommended: 'Ditawarkan paling atas dan diberi label disarankan.',
  optional: 'Pelanggan bebas memilih.',
}

const attachmentOrder: Record<AddOnAttachmentKind, number> = { mandatory: 0, recommended: 1, optional: 2 }

const byName = (a: { name: string }, b: { name: string }) => a.name.localeCompare(b.name, 'id', { sensitivity: 'base' })

const cycleOrder: Record<string, number> = { daily: 0, weekly: 1, monthly: 2, yearly: 3 }
const byCycleThenPrice = (a: Plan | AddOn, b: Plan | AddOn) =>
  (cycleOrder[a.billing_cycle] ?? 9) - (cycleOrder[b.billing_cycle] ?? 9) || a.price - b.price || byName(a, b)

const byAttachment = (a: AttachedAddOn, b: AttachedAddOn) =>
  attachmentOrder[a.attachment] - attachmentOrder[b.attachment] || byCycleThenPrice(a.addOn, b.addOn)

export const isArchived = (item: { archived_at?: string | null }) => Boolean(item.archived_at)

/** The catalog items that can be archived, as named in their API path. */
export type ArchivableKind = 'products' | 'plans' | 'add-ons'

const archivableNoun: Record<ArchivableKind, string> = { products: 'Produk', plans: 'Plan', 'add-ons': 'Add-on' }

export interface ArchiveConfirmCopy {
  title: string
  /** Sentence start before the item's name, e.g. "Produk". */
  noun: string
  /** Rest of the sentence after the name. */
  effect: string
  confirmLabel: string
}

/** Text of the dialog that confirms archiving or restoring a product, plan or add-on. */
export function archiveConfirmCopy(kind: ArchivableKind, archiving: boolean): ArchiveConfirmCopy {
  const noun = archivableNoun[kind]
  if (!archiving) {
    return {
      title: `Pulihkan ${noun.toLowerCase()}?`,
      noun,
      effect: 'akan aktif lagi dan bisa dipilih untuk langganan baru.',
      confirmLabel: 'Pulihkan',
    }
  }
  const effect =
    kind === 'add-ons'
      ? 'tidak akan muncul di checkout dan tidak bisa ditambahkan ke langganan baru. Langganan yang sudah memakainya tetap ditagih.'
      : 'tidak akan muncul di checkout dan tidak bisa dipilih untuk langganan baru. Langganan yang sudah berjalan tetap ditagih.'
  return { title: `Arsipkan ${noun.toLowerCase()}?`, noun, effect: `${effect} Anda bisa memulihkannya kapan saja.`, confirmLabel: 'Arsipkan' }
}

/**
 * Whether a plan or add-on can be sold: not archived and approved. Items
 * created by sales wait for an admin; rejected ones can only be deleted.
 */
export const isSellable = (item: { archived_at?: string | null; approval_status?: string }) =>
  !isArchived(item) && (item.approval_status === undefined || item.approval_status === 'approved')

/**
 * Services in name order, each with its products (plans and attached add-ons)
 * and its own add-ons. Archived products, plans and add-ons are left out
 * unless `withArchived` is set.
 */
export function groupCatalog(
  services: Service[],
  products: Product[],
  plans: Plan[],
  addOns: AddOn[],
  withArchived = false,
): CatalogGroup[] {
  const keep = <T extends { archived_at?: string | null }>(item: T) => withArchived || !isArchived(item)
  return [...services].sort(byName).map((service) => {
    const serviceAddOns = addOns.filter((addOn) => addOn.service_id === service.id && keep(addOn)).sort(byCycleThenPrice)
    return {
      service,
      addOns: serviceAddOns,
      products: products
        .filter((product) => product.service_id === service.id && keep(product))
        .sort(byName)
        .map((product) => ({
          product,
          plans: plans.filter((plan) => plan.product_id === product.id && keep(plan)).sort(byCycleThenPrice),
          addOns: serviceAddOns
            .flatMap((addOn) =>
              (addOn.attachments ?? [])
                .filter((item) => item.product_id === product.id)
                .map((item) => ({ addOn, attachment: item.attachment })),
            )
            .sort(byAttachment),
        })),
    }
  })
}

/** Archived products, plans and add-ons, for the "Arsip" view. */
export function countArchived(products: Product[], plans: Plan[], addOns: AddOn[]) {
  return products.filter(isArchived).length + plans.filter(isArchived).length + addOns.filter(isArchived).length
}

/**
 * Keeps groups and products whose service, product, plan or add-on name
 * contains the query. A service that matches keeps all its products.
 */
export function filterCatalog(groups: CatalogGroup[], query: string): CatalogGroup[] {
  const needle = query.trim().toLocaleLowerCase('id')
  if (!needle) return groups
  const has = (name: string) => name.toLocaleLowerCase('id').includes(needle)
  return groups.flatMap((group) => {
    if (has(group.service.name)) return [group]
    const products = group.products.filter(
      (item) => has(item.product.name) || item.plans.some((plan) => has(plan.name)) || item.addOns.some(({ addOn }) => has(addOn.name)),
    )
    const addOns = group.addOns.filter((addOn) => has(addOn.name))
    return products.length > 0 || addOns.length > 0 ? [{ ...group, products, addOns }] : []
  })
}

export function findCatalogProduct(groups: CatalogGroup[], productId: string | null): CatalogProduct | null {
  if (!productId) return null
  for (const group of groups) {
    const found = group.products.find((item) => item.product.id === productId)
    if (found) return found
  }
  return null
}

export function findCatalogGroup(groups: CatalogGroup[], serviceId: string | null | undefined): CatalogGroup | null {
  return groups.find((group) => group.service.id === serviceId) ?? null
}

export function firstCatalogProduct(groups: CatalogGroup[]): CatalogProduct | null {
  return groups.find((group) => group.products.length > 0)?.products[0] ?? null
}

/**
 * Add-ons can only be added to plans with the same billing cycle. Returns the
 * add-ons of a product that no plan of that product can use.
 */
export function unusableAddOns(item: CatalogProduct): AddOn[] {
  const cycles = new Set(item.plans.filter(isSellable).map((plan) => plan.billing_cycle))
  return item.addOns.filter(({ addOn }) => !cycles.has(addOn.billing_cycle)).map(({ addOn }) => addOn)
}

/** Service add-ons not attached to the product yet and not archived: what "Tempel add-on" offers. */
export function attachableAddOns(group: CatalogGroup, item: CatalogProduct): AddOn[] {
  const attached = new Set(item.addOns.map(({ addOn }) => addOn.id))
  return group.addOns.filter((addOn) => !isArchived(addOn) && !attached.has(addOn.id))
}

/** Products of the service that offer the add-on, with how. */
export function addOnUsage(group: CatalogGroup, addOn: AddOn): Array<{ product: Product; attachment: AddOnAttachmentKind }> {
  return (addOn.attachments ?? []).flatMap((item) => {
    const found = group.products.find((entry) => entry.product.id === item.product_id)
    return found ? [{ product: found.product, attachment: item.attachment }] : []
  })
}

/**
 * Add-ons a new subscription to `plan` can carry: attached to the plan's
 * product, not archived, approved, same billing cycle; mandatory first. With
 * `checkoutOnly`, add-ons hidden from checkout are left out unless mandatory.
 */
export function addOnsForPlan(addOns: AddOn[], plan: Pick<Plan, 'product_id' | 'billing_cycle'> | null, checkoutOnly = false): AttachedAddOn[] {
  if (!plan) return []
  return addOns
    .flatMap((addOn) => {
      if (!isSellable(addOn) || addOn.billing_cycle !== plan.billing_cycle) return []
      const link = (addOn.attachments ?? []).find((item) => item.product_id === plan.product_id)
      if (!link) return []
      if (checkoutOnly && !addOn.visible_in_checkout && link.attachment !== 'mandatory') return []
      return [{ addOn, attachment: link.attachment }]
    })
    .sort(byAttachment)
}

// ---------- "Buat produk" form ----------

export interface PlanDraft {
  name: string
  price: string
  billing_cycle: string
  trial_days: string
}

export interface AddOnDraft {
  name: string
  price: string
  billing_cycle: string
  visible_in_checkout: boolean
  /** How the add-on is offered on the new product. */
  attachment: AddOnAttachmentKind
}

export interface ProductDraft {
  /** An existing service id, or '' to create `newServiceName`. */
  serviceId: string
  newServiceName: string
  name: string
  description: string
  plans: PlanDraft[]
  addOns: AddOnDraft[]
}

export function emptyPlanDraft(billingCycle = 'monthly'): PlanDraft {
  return { name: billingCycle === 'yearly' ? 'Tahunan' : 'Bulanan', price: '', billing_cycle: billingCycle, trial_days: '0' }
}

export function emptyAddOnDraft(): AddOnDraft {
  return { name: '', price: '', billing_cycle: 'monthly', visible_in_checkout: true, attachment: 'optional' }
}

export function emptyProductDraft(serviceId = ''): ProductDraft {
  return { serviceId, newServiceName: '', name: '', description: '', plans: [emptyPlanDraft()], addOns: [] }
}

const isBlankPlan = (plan: PlanDraft) => !plan.name.trim() && !plan.price.trim()
const isBlankAddOn = (addOn: AddOnDraft) => !addOn.name.trim() && !addOn.price.trim()


export interface DraftErrors {
  service?: string
  name?: string
  plans: Record<number, string>
  addOns: Record<number, string>
  /** Problem with the form as a whole, shown above the save button. */
  form?: string
}

export function hasDraftErrors(errors: DraftErrors) {
  return Boolean(errors.service || errors.name || errors.form || Object.keys(errors.plans).length || Object.keys(errors.addOns).length)
}

/** Checks the form before anything is saved. Empty plan and add-on rows are ignored. */
export function validateProductDraft(draft: ProductDraft): DraftErrors {
  const errors: DraftErrors = { plans: {}, addOns: {} }
  if (!draft.serviceId && !draft.newServiceName.trim()) errors.service = 'Pilih layanan atau tulis nama layanan baru.'
  if (!draft.name.trim()) errors.name = 'Isi nama produk.'

  draft.plans.forEach((plan, index) => {
    if (isBlankPlan(plan)) return
    if (!plan.name.trim()) errors.plans[index] = 'Isi nama plan.'
    else {
      const price = priceError(plan.price)
      if (price) errors.plans[index] = price
      else if (plan.trial_days.trim() && !/^\d+$/.test(plan.trial_days.trim())) errors.plans[index] = 'Masa trial harus angka hari.'
    }
  })
  if (draft.plans.every(isBlankPlan)) errors.form = 'Tambahkan minimal satu plan supaya produk bisa dijual.'

  draft.addOns.forEach((addOn, index) => {
    if (isBlankAddOn(addOn)) return
    if (!addOn.name.trim()) errors.addOns[index] = 'Isi nama add-on.'
    else {
      const price = priceError(addOn.price)
      if (price) errors.addOns[index] = price
    }
  })
  return errors
}

/** Add-on rows whose billing cycle matches none of the filled plan rows. */
export function draftAddOnsWithoutPlan(draft: ProductDraft): number[] {
  const cycles = new Set(draft.plans.filter((plan) => !isBlankPlan(plan)).map((plan) => plan.billing_cycle))
  return draft.addOns.flatMap((addOn, index) => (!isBlankAddOn(addOn) && !cycles.has(addOn.billing_cycle) ? [index] : []))
}

export interface QuickCreateApi {
  createService: (payload: { name: string }) => Promise<{ id: string }>
  createProduct: (payload: { service_id: string; name: string; description: string; status: string }) => Promise<{ id: string }>
  createPlan: (payload: { product_id: string; name: string; price: number; billing_cycle: string; trial_days: number }) => Promise<unknown>
  createAddOn: (payload: {
    product_id: string
    name: string
    price: number
    billing_cycle: string
    visible_in_checkout: boolean
    attachment: AddOnAttachmentKind
  }) => Promise<unknown>
}

export interface QuickCreateResult {
  /** Set once the product exists, even if some plans or add-ons failed. */
  productId: string | null
  /** Names of plans and add-ons that could not be saved, with the reason. */
  failed: Array<{ kind: 'plan' | 'addon'; name: string; message: string }>
}

const messageOf = (error: unknown) => (error instanceof Error && error.message ? error.message : 'Gagal disimpan.')

/**
 * Saves a validated draft: service (if new), product, then each plan and
 * add-on. Fails as a whole only if the service or product cannot be created;
 * after that, every plan and add-on is attempted and failures are reported, so
 * nothing already saved is lost and the user can retry just the missing rows.
 */
export async function runQuickCreate(draft: ProductDraft, api: QuickCreateApi): Promise<QuickCreateResult> {
  const serviceId = draft.serviceId || (await api.createService({ name: draft.newServiceName.trim() })).id
  const product = await api.createProduct({
    service_id: serviceId,
    name: draft.name.trim(),
    description: draft.description.trim(),
    status: 'active',
  })
  const result: QuickCreateResult = { productId: product.id, failed: [] }

  for (const plan of draft.plans.filter((row) => !isBlankPlan(row))) {
    try {
      await api.createPlan({
        product_id: product.id,
        name: plan.name.trim(),
        price: Number(plan.price.trim()),
        billing_cycle: plan.billing_cycle,
        trial_days: Number(plan.trial_days.trim()) || 0,
      })
    } catch (error) {
      result.failed.push({ kind: 'plan', name: plan.name.trim(), message: messageOf(error) })
    }
  }
  for (const addOn of draft.addOns.filter((row) => !isBlankAddOn(row))) {
    try {
      await api.createAddOn({
        product_id: product.id,
        name: addOn.name.trim(),
        price: Number(addOn.price.trim()),
        billing_cycle: addOn.billing_cycle,
        visible_in_checkout: addOn.visible_in_checkout,
        attachment: addOn.attachment ?? 'optional',
      })
    } catch (error) {
      result.failed.push({ kind: 'addon', name: addOn.name.trim(), message: messageOf(error) })
    }
  }
  return result
}
