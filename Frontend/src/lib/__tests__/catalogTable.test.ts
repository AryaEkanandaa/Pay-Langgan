import { describe, expect, it } from 'vitest'
import type { AddOn, AddOnAttachment, Plan, Product, Service } from '../api'
import {
  addOnRows,
  catalogStatus,
  catalogView,
  pageRows,
  planRows,
  priceRange,
  productRows,
  searchRows,
  serviceRows,
} from '../catalogTable'

const service = (id: string, name: string): Service => ({ id, business_id: 'b', name, description: '', meta: null, created_at: '' })
const product = (id: string, serviceId: string, name: string, extra: Partial<Product> = {}): Product => ({
  id,
  service_id: serviceId,
  name,
  description: '',
  status: 'active',
  meta: null,
  archived_at: null,
  subscription_count: 0,
  created_at: '',
  ...extra,
})
const plan = (id: string, productId: string, name: string, price: number, extra: Partial<Plan> = {}): Plan => ({
  id,
  public_id: id,
  product_id: productId,
  name,
  price,
  billing_cycle: 'monthly',
  trial_days: 0,
  meta: null,
  archived_at: null,
  subscription_count: 0,
  created_at: '',
  ...extra,
})
const addOn = (id: string, serviceId: string, name: string, attachments: AddOnAttachment[], extra: Partial<AddOn> = {}): AddOn => ({
  id,
  service_id: serviceId,
  name,
  price: 1000,
  billing_cycle: 'monthly',
  visible_in_checkout: true,
  meta: null,
  archived_at: null,
  subscription_count: 0,
  attachments,
  created_at: '',
  ...extra,
})

const archived = { archived_at: '2026-12-01T00:00:00Z' }
const services = [service('s2', 'Software kasir'), service('s1', 'Aplikasi absensi')]
const products = [
  product('p1', 's2', 'Kasirku Pro'),
  product('p2', 's2', 'Kasirku Lama', archived),
  product('p3', 's1', 'Absen Harian'),
  product('p4', 'hilang', 'Tanpa layanan'),
]
const plans = [
  plan('pl1', 'p1', 'Bulanan', 499000),
  plan('pl2', 'p1', 'Tahunan', 4990000, { billing_cycle: 'yearly' }),
  plan('pl3', 'p1', 'Lama', 99000, archived),
  plan('pl4', 'p3', 'Per karyawan', 10000),
]
const addOns = [
  addOn('a1', 's2', 'Outlet tambahan', [{ product_id: 'p1', attachment: 'optional' }, { product_id: 'p2', attachment: 'mandatory' }]),
  addOn('a2', 's2', 'Printer lama', [{ product_id: 'p1', attachment: 'optional' }], archived),
  addOn('a3', 's1', 'Belum dipakai', []),
]

describe('catalogView', () => {
  it('takes the URL first, then the remembered view, then cards', () => {
    expect(catalogView('tabel', 'kartu')).toBe('tabel')
    expect(catalogView('kartu', 'tabel')).toBe('kartu')
    expect(catalogView(null, 'tabel')).toBe('tabel')
    expect(catalogView('aneh', 'aneh')).toBe('kartu')
    expect(catalogView(null, null)).toBe('kartu')
  })
})

describe('catalogStatus', () => {
  it('marks archived, switched-off and live items', () => {
    expect(catalogStatus(archived)).toEqual({ label: 'Diarsipkan', tone: 'muted' })
    expect(catalogStatus({ archived_at: null, status: 'inactive' })).toEqual({ label: 'Nonaktif', tone: 'muted' })
    expect(catalogStatus({ archived_at: null, status: 'active' })).toEqual({ label: 'Aktif', tone: 'paid' })
    expect(catalogStatus({ archived_at: null })).toEqual({ label: 'Aktif', tone: 'paid' })
  })
})

describe('priceRange', () => {
  it('shows one price, a range, or that there is no plan', () => {
    expect(priceRange([])).toBe('Belum ada plan')
    expect(priceRange([{ price: 10000 }]).replace(/\s/g, ' ')).toBe('Rp 10.000')
    expect(priceRange([{ price: 4990000 }, { price: 499000 }]).replace(/\s/g, ' ')).toBe('Rp 499.000 – Rp 4.990.000')
  })
})

describe('serviceRows', () => {
  it('sorts services by name and counts their live products', () => {
    expect(serviceRows(services, products).map((row) => [row.service.name, row.productCount])).toEqual([
      ['Aplikasi absensi', 1],
      ['Software kasir', 1],
    ])
  })
})

describe('productRows', () => {
  const rows = productRows(services, products, plans, addOns)

  it('counts live plans and live attached add-ons, with the price range of live plans', () => {
    const pro = rows.find((row) => row.product.id === 'p1')!
    expect(pro.service?.name).toBe('Software kasir')
    expect(pro.planCount).toBe(2)
    expect(pro.addOnCount).toBe(1)
    expect(pro.prices.replace(/\s/g, ' ')).toBe('Rp 499.000 – Rp 4.990.000')
  })

  it('puts archived products last and orders the rest by service, then name', () => {
    expect(rows.map((row) => row.product.id)).toEqual(['p4', 'p3', 'p1', 'p2'])
    expect(rows[0].service).toBeNull()
  })
})

describe('planRows', () => {
  it('pairs each plan with its product, archived last, then by product and price', () => {
    expect(planRows(products, plans).map((row) => [row.plan.id, row.product?.name])).toEqual([
      ['pl4', 'Absen Harian'],
      ['pl1', 'Kasirku Pro'],
      ['pl2', 'Kasirku Pro'],
      ['pl3', 'Kasirku Pro'],
    ])
  })
})

describe('addOnRows', () => {
  it('lists the products each add-on is attached to', () => {
    const rows = addOnRows(services, products, addOns)
    expect(rows.map((row) => row.addOn.id)).toEqual(['a3', 'a1', 'a2'])
    expect(rows[1].products.map((item) => item.id)).toEqual(['p1', 'p2'])
    expect(rows[0].products).toEqual([])
    expect(rows[0].service?.name).toBe('Aplikasi absensi')
  })
})

describe('searchRows', () => {
  const rows = productRows(services, products, plans, addOns)

  it('matches any given text, ignoring case and spaces around the query', () => {
    expect(searchRows(rows, '  KASIRKU ', (row) => [row.product.name]).map((row) => row.product.id)).toEqual(['p1', 'p2'])
    expect(searchRows(rows, 'absensi', (row) => [row.product.name, row.service?.name]).map((row) => row.product.id)).toEqual(['p3'])
  })

  it('keeps every row for an empty query and skips missing texts', () => {
    expect(searchRows(rows, ' ', (row) => [row.product.name])).toHaveLength(4)
    expect(searchRows(rows, 'kasir', (row) => [row.service?.name]).map((row) => row.product.id)).toEqual(['p1', 'p2'])
  })
})

describe('pageRows', () => {
  const items = Array.from({ length: 23 }, (_, index) => index)

  it('slices the asked page', () => {
    expect(pageRows(items, 2, 10)).toEqual({ items: [10, 11, 12, 13, 14, 15, 16, 17, 18, 19], page: 2, totalPages: 3 })
    expect(pageRows(items, 3, 10).items).toEqual([20, 21, 22])
  })

  it('moves back to the last page when the asked one is gone, and has one page when empty', () => {
    expect(pageRows(items, 9, 10).page).toBe(3)
    expect(pageRows([], 1, 10)).toEqual({ items: [], page: 1, totalPages: 1 })
    expect(pageRows(items, 0, 10).page).toBe(1)
  })
})
