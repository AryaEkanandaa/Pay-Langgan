import { describe, expect, it } from 'vitest'
import type { AddOn, AddOnAttachment, Plan, Product, Service } from '../api'
import {
  archiveConfirmCopy,
  billingCycles,
  isSellable,
  addOnsForPlan,
  addOnUsage,
  attachableAddOns,
  countArchived,
  draftAddOnsWithoutPlan,
  findCatalogGroup,
  emptyProductDraft,
  filterCatalog,
  findCatalogProduct,
  firstCatalogProduct,
  groupCatalog,
  hasDraftErrors,
  runQuickCreate,
  unusableAddOns,
  validateProductDraft,
  type ProductDraft,
  type QuickCreateApi,
} from '../catalog'

const service = (id: string, name: string): Service => ({ id, business_id: 'b', name, description: '', meta: null, created_at: '' })
const product = (id: string, serviceId: string, name: string): Product => ({
  id,
  service_id: serviceId,
  name,
  description: '',
  status: 'active',
  meta: null,
  archived_at: null,
  subscription_count: 0,
  created_at: '',
})
const plan = (id: string, productId: string, name: string, price: number, cycle = 'monthly'): Plan => ({
  id,
  public_id: id,
  product_id: productId,
  name,
  price,
  billing_cycle: cycle,
  trial_days: 0,
  meta: null,
  archived_at: null,
  subscription_count: 0,
  created_at: '',
})
const addOn = (id: string, serviceId: string, name: string, cycle: string, attachments: AddOnAttachment[]): AddOn => ({
  id,
  service_id: serviceId,
  name,
  price: 1000,
  billing_cycle: cycle,
  visible_in_checkout: true,
  meta: null,
  archived_at: null,
  subscription_count: 0,
  attachments,
  created_at: '',
})

const services = [service('s2', 'Software kasir'), service('s1', 'Aplikasi absensi'), service('s3', 'Kosong')]
const products = [product('p1', 's2', 'Kasirku Pro'), product('p2', 's2', 'Kasirku Lite'), product('p3', 's1', 'Absen Harian')]
const plans = [
  plan('pl1', 'p1', 'Tahunan', 4990000, 'yearly'),
  plan('pl2', 'p1', 'Bulanan', 499000),
  plan('pl3', 'p3', 'Per karyawan', 10000),
]
const addOns = [
  addOn('a1', 's2', 'Outlet tambahan', 'monthly', [{ product_id: 'p1', attachment: 'optional' }, { product_id: 'p2', attachment: 'mandatory' }]),
  addOn('a2', 's2', 'Printer struk', 'weekly', [{ product_id: 'p1', attachment: 'optional' }]),
  addOn('a3', 's2', 'Pelatihan', 'monthly', [{ product_id: 'p1', attachment: 'mandatory' }]),
  addOn('a4', 's2', 'Belum dipakai', 'monthly', []),
]

describe('groupCatalog', () => {
  const groups = groupCatalog(services, products, plans, addOns)

  it('orders services and products by name and attaches plans and add-ons', () => {
    expect(groups.map((group) => group.service.name)).toEqual(['Aplikasi absensi', 'Kosong', 'Software kasir'])
    expect(groups[2].products.map((item) => item.product.name)).toEqual(['Kasirku Lite', 'Kasirku Pro'])
    expect(groups[1].products).toEqual([])
  })

  it('lists plans by cycle, monthly before yearly', () => {
    const pro = findCatalogProduct(groups, 'p1')
    expect(pro?.plans.map((item) => item.name)).toEqual(['Bulanan', 'Tahunan'])
    expect(pro?.addOns.map(({ addOn }) => addOn.name)).toEqual(['Pelatihan', 'Printer struk', 'Outlet tambahan'])
  })

  it('shares one add-on between products, each with its own attachment', () => {
    const lite = findCatalogProduct(groups, 'p2')!
    expect(lite.addOns).toEqual([{ addOn: addOns[0], attachment: 'mandatory' }])
    const kasir = findCatalogGroup(groups, 's2')!
    expect(kasir.addOns.map((item) => item.id)).toEqual(['a2', 'a4', 'a1', 'a3'])
    expect(addOnUsage(kasir, addOns[0]).map((item) => `${item.product.id}:${item.attachment}`)).toEqual(['p1:optional', 'p2:mandatory'])
    expect(attachableAddOns(kasir, lite).map((item) => item.id)).toEqual(['a2', 'a4', 'a3'])
  })

  it('finds the first product, skipping empty services', () => {
    expect(firstCatalogProduct(groups)?.product.id).toBe('p3')
    expect(findCatalogProduct(groups, 'missing')).toBeNull()
    expect(firstCatalogProduct([])).toBeNull()
  })

  it('flags add-ons whose cycle no plan uses', () => {
    const pro = findCatalogProduct(groups, 'p1')!
    expect(unusableAddOns(pro).map((item) => item.name)).toEqual(['Printer struk'])
  })
})

describe('archive', () => {
  const archivedPlan = { ...plans[0], archived_at: '2026-12-01T00:00:00Z' }
  const archivedProduct = { ...products[1], archived_at: '2026-12-01T00:00:00Z' }
  const archivedAddOn = { ...addOns[2], archived_at: '2026-12-01T00:00:00Z' }
  const all = [archivedPlan, ...plans.slice(1)]
  const someProducts = [products[0], archivedProduct, products[2]]
  const someAddOns = [addOns[0], addOns[1], archivedAddOn, addOns[3]]

  it('hides archived items unless asked', () => {
    const hidden = groupCatalog(services, someProducts, all, someAddOns)
    expect(findCatalogProduct(hidden, 'p2')).toBeNull()
    expect(findCatalogProduct(hidden, 'p1')?.plans.map((item) => item.id)).toEqual(['pl2'])
    expect(findCatalogProduct(hidden, 'p1')?.addOns.map(({ addOn }) => addOn.id)).toEqual(['a2', 'a1'])
    const shown = groupCatalog(services, someProducts, all, someAddOns, true)
    expect(findCatalogProduct(shown, 'p2')).not.toBeNull()
    expect(findCatalogProduct(shown, 'p1')?.plans).toHaveLength(2)
    expect(countArchived(someProducts, all, someAddOns)).toBe(3)
  })
})

describe('addOnsForPlan', () => {
  it('offers attached add-ons of the same cycle, mandatory first', () => {
    expect(addOnsForPlan(addOns, plans[1]).map(({ addOn, attachment }) => `${addOn.id}:${attachment}`)).toEqual(['a3:mandatory', 'a1:optional'])
    expect(addOnsForPlan(addOns, { product_id: 'p2', billing_cycle: 'monthly' }).map(({ addOn }) => addOn.id)).toEqual(['a1'])
    expect(addOnsForPlan(addOns, null)).toEqual([])
  })

  it('leaves out archived add-ons, and hidden ones in checkout unless mandatory', () => {
    const hidden = [{ ...addOns[0], visible_in_checkout: false }, { ...addOns[2], visible_in_checkout: false }]
    expect(addOnsForPlan(hidden, plans[1], true).map(({ addOn }) => addOn.id)).toEqual(['a3'])
    expect(addOnsForPlan([{ ...addOns[2], archived_at: 'x' }], plans[1])).toEqual([])
  })

  it('leaves out add-ons waiting for or refused admin approval', () => {
    expect(addOnsForPlan([{ ...addOns[2], approval_status: 'pending' }, { ...addOns[0], approval_status: 'rejected' }], plans[1])).toEqual([])
    expect(addOnsForPlan([{ ...addOns[2], approval_status: 'approved' }], plans[1])).toHaveLength(1)
  })
})

describe('isSellable', () => {
  it('sells only approved items that are not archived', () => {
    expect(isSellable(plans[0])).toBe(true)
    expect(isSellable({ ...plans[0], approval_status: 'approved' })).toBe(true)
    expect(isSellable({ ...plans[0], approval_status: 'pending' })).toBe(false)
    expect(isSellable({ ...plans[0], approval_status: 'rejected' })).toBe(false)
    expect(isSellable({ ...plans[0], archived_at: 'x', approval_status: 'approved' })).toBe(false)
  })
})

describe('filterCatalog', () => {
  const groups = groupCatalog(services, products, plans, addOns)

  it('matches product, plan and add-on names', () => {
    expect(filterCatalog(groups, 'lite').flatMap((g) => g.products.map((p) => p.product.id))).toEqual(['p2'])
    expect(filterCatalog(groups, 'karyawan').flatMap((g) => g.products.map((p) => p.product.id))).toEqual(['p3'])
    expect(filterCatalog(groups, 'OUTLET').flatMap((g) => g.products.map((p) => p.product.id))).toEqual(['p2', 'p1'])
  })

  it('keeps every product of a matching service, and everything for an empty query', () => {
    expect(filterCatalog(groups, 'software')[0].products).toHaveLength(2)
    expect(filterCatalog(groups, '  ')).toBe(groups)
    expect(filterCatalog(groups, 'tidak ada')).toEqual([])
    expect(filterCatalog(groups, 'belum dipakai')[0].addOns.map((item) => item.id)).toEqual(['a4'])
  })
})

describe('validateProductDraft', () => {
  const valid = (): ProductDraft => ({
    ...emptyProductDraft('s1'),
    name: 'Kasirku Pro',
    plans: [{ name: 'Bulanan', price: '499000', billing_cycle: 'monthly', trial_days: '14' }],
  })

  it('accepts a filled draft', () => {
    expect(hasDraftErrors(validateProductDraft(valid()))).toBe(false)
  })

  it('needs a service, a product name and one plan', () => {
    const errors = validateProductDraft({ ...emptyProductDraft(), plans: [] })
    expect(errors.service).toBeTruthy()
    expect(errors.name).toBeTruthy()
    expect(errors.form).toBeTruthy()
  })

  it('accepts a new service name instead of an existing one', () => {
    expect(validateProductDraft({ ...valid(), serviceId: '', newServiceName: 'Aplikasi baru' }).service).toBeUndefined()
  })

  it('checks prices and trial days per row, ignoring empty rows', () => {
    const draft = valid()
    draft.plans.push({ name: 'Tahunan', price: '4.990.000', billing_cycle: 'yearly', trial_days: '0' })
    draft.plans.push({ name: '', price: '', billing_cycle: 'monthly', trial_days: '0' })
    draft.plans.push({ name: 'Mingguan', price: '50000', billing_cycle: 'weekly', trial_days: 'dua' })
    draft.addOns = [{ name: '', price: '1000', billing_cycle: 'monthly', visible_in_checkout: true, attachment: 'optional' as const }]
    const errors = validateProductDraft(draft)
    expect(Object.keys(errors.plans)).toEqual(['1', '3'])
    expect(errors.addOns[0]).toBe('Isi nama add-on.')
  })

  it('points out add-ons no plan can use', () => {
    const draft = valid()
    draft.addOns = [
      { name: 'Outlet', price: '150000', billing_cycle: 'monthly', visible_in_checkout: true, attachment: 'optional' as const },
      { name: 'Arsip', price: '1000000', billing_cycle: 'yearly', visible_in_checkout: true, attachment: 'optional' as const },
    ]
    expect(draftAddOnsWithoutPlan(draft)).toEqual([1])
  })
})

describe('runQuickCreate', () => {
  function fakeApi(failPlan?: string) {
    const calls: string[] = []
    const api: QuickCreateApi = {
      createService: async (payload) => {
        calls.push(`service:${payload.name}`)
        return { id: 'new-s' }
      },
      createProduct: async (payload) => {
        calls.push(`product:${payload.name}@${payload.service_id}`)
        return { id: 'new-p' }
      },
      createPlan: async (payload) => {
        calls.push(`plan:${payload.name}:${payload.price}:${payload.trial_days}@${payload.product_id}`)
        if (payload.name === failPlan) throw new Error('Harga terlalu besar')
      },
      createAddOn: async (payload) => {
        calls.push(`addon:${payload.name}:${payload.attachment}@${payload.product_id}`)
      },
    }
    return { api, calls }
  }

  const draft: ProductDraft = {
    serviceId: '',
    newServiceName: ' Software kasir ',
    name: 'Kasirku Pro',
    description: '',
    plans: [
      { name: 'Bulanan', price: '499000', billing_cycle: 'monthly', trial_days: '' },
      { name: '', price: '', billing_cycle: 'monthly', trial_days: '0' },
      { name: 'Tahunan', price: '4990000', billing_cycle: 'yearly', trial_days: '14' },
    ],
    addOns: [{ name: 'Outlet tambahan', price: '150000', billing_cycle: 'monthly', visible_in_checkout: true, attachment: 'mandatory' as const }],
  }

  it('creates the service, the product, then each filled row in order', async () => {
    const { api, calls } = fakeApi()
    const result = await runQuickCreate(draft, api)
    expect(result).toEqual({ productId: 'new-p', failed: [] })
    expect(calls).toEqual([
      'service:Software kasir',
      'product:Kasirku Pro@new-s',
      'plan:Bulanan:499000:0@new-p',
      'plan:Tahunan:4990000:14@new-p',
      'addon:Outlet tambahan:mandatory@new-p',
    ])
  })

  it('uses an existing service without creating one', async () => {
    const { api, calls } = fakeApi()
    await runQuickCreate({ ...draft, serviceId: 's1' }, api)
    expect(calls[0]).toBe('product:Kasirku Pro@s1')
  })

  it('keeps going when one plan fails and reports it', async () => {
    const { api, calls } = fakeApi('Bulanan')
    const result = await runQuickCreate(draft, api)
    expect(result.productId).toBe('new-p')
    expect(result.failed).toEqual([{ kind: 'plan', name: 'Bulanan', message: 'Harga terlalu besar' }])
    expect(calls).toContain('addon:Outlet tambahan:mandatory@new-p')
  })

  it('fails as a whole when the product cannot be created', async () => {
    const { api } = fakeApi()
    api.createProduct = async () => {
      throw new Error('Nama produk sudah dipakai')
    }
    await expect(runQuickCreate(draft, api)).rejects.toThrow('Nama produk sudah dipakai')
  })
})

describe('billing cycles', () => {
  it('offers only the cycles the backend accepts', () => {
    expect([...billingCycles]).toEqual(['monthly', 'yearly'])
  })
})

describe('archiveConfirmCopy', () => {
  it('names the item and keeps running subscriptions billed when archiving', () => {
    const copy = archiveConfirmCopy('products', true)
    expect(copy.title).toBe('Arsipkan produk?')
    expect(copy.noun).toBe('Produk')
    expect(copy.confirmLabel).toBe('Arsipkan')
    expect(copy.effect).toContain('Langganan yang sudah berjalan tetap ditagih.')
  })

  it('speaks of adding an add-on, not choosing it', () => {
    const copy = archiveConfirmCopy('add-ons', true)
    expect(copy.title).toBe('Arsipkan add-on?')
    expect(copy.effect).toContain('tidak bisa ditambahkan ke langganan baru')
  })

  it('offers to restore an archived plan', () => {
    const copy = archiveConfirmCopy('plans', false)
    expect(copy.title).toBe('Pulihkan plan?')
    expect(copy.confirmLabel).toBe('Pulihkan')
    expect(copy.effect).toBe('akan aktif lagi dan bisa dipilih untuk langganan baru.')
  })
})
