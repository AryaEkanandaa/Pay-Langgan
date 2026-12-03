import type { StampTone } from '../ui/StatusStamp'

/** Sample data shown on the landing page. Every business and amount is invented. */

/** The one subscription that carries the hero and the how-it-works story. */
export const example = {
  seller: 'Kasirku',
  customer: 'Toko Sinar Jaya',
  email: 'billing@sinarjaya.id',
  plan: 'Kasirku Pro bulanan',
  planPrice: 'Rp 499.000',
  addon: 'Outlet tambahan',
  addonPrice: 'Rp 150.000',
  coupon: 'Kupon HEMAT20',
  couponPrice: '-Rp 100.000',
  total: 549000,
  totalLabel: 'Rp 549.000',
  invoice: 'INV-202612-0142',
}

/** Kinds of businesses that bill on a schedule, shown in the marquee. */
export interface BusinessExample {
  kind: string
  plan: string
  amount: string
  tone: StampTone
  label: string
}

export const businessRowA: BusinessExample[] = [
  { kind: 'Software kasir', plan: 'Paket Pro bulanan', amount: 'Rp 499.000', tone: 'paid', label: 'Lunas' },
  { kind: 'Aplikasi HR', plan: 'Paket tim 50 orang', amount: 'Rp 1.250.000', tone: 'waiting', label: 'Menunggu bayar' },
  { kind: 'Software klinik', plan: 'Paket praktik', amount: 'Rp 750.000', tone: 'paid', label: 'Lunas' },
  { kind: 'Aplikasi gudang', plan: 'Paket inventori', amount: 'Rp 650.000', tone: 'paid', label: 'Lunas' },
  { kind: 'Sistem sekolah', plan: 'Paket per semester', amount: 'Rp 2.000.000', tone: 'waiting', label: 'Menunggu bayar' },
  { kind: 'Toko online', plan: 'Paket bisnis', amount: 'Rp 0', tone: 'info', label: 'Masa trial' },
  { kind: 'Software akuntansi', plan: 'Paket UMKM', amount: 'Rp 349.000', tone: 'void', label: 'Gagal' },
  { kind: 'Aplikasi reservasi', plan: 'Paket salon', amount: 'Rp 249.000', tone: 'paid', label: 'Lunas' },
]

export const businessRowB: BusinessExample[] = [
  { kind: 'Aplikasi CRM', plan: 'Paket tim penjualan', amount: 'Rp 899.000', tone: 'paid', label: 'Lunas' },
  { kind: 'Aplikasi absensi', plan: 'Paket 100 karyawan', amount: 'Rp 1.000.000', tone: 'waiting', label: 'Menunggu bayar' },
  { kind: 'Hosting dan domain', plan: 'Paket tahunan', amount: 'Rp 1.800.000', tone: 'paid', label: 'Lunas' },
  { kind: 'Software laundry', plan: 'Paket per outlet', amount: 'Rp 0', tone: 'info', label: 'Masa trial' },
  { kind: 'Pusat kebugaran', plan: 'Membership bulanan', amount: 'Rp 350.000', tone: 'paid', label: 'Lunas' },
  { kind: 'Ruang kerja bersama', plan: 'Meja fleksibel', amount: 'Rp 750.000', tone: 'waiting', label: 'Menunggu bayar' },
  { kind: 'Kursus online', plan: 'Kelas bulanan', amount: 'Rp 150.000', tone: 'void', label: 'Gagal' },
  { kind: 'Majalah digital', plan: 'Langganan bulanan', amount: 'Rp 59.000', tone: 'paid', label: 'Lunas' },
]
