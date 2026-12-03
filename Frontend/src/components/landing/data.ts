import type { StampTone } from '../ui/StatusStamp'

/** Sample data shown on the landing page. Every name and amount is invented. */

export interface SamplePayment {
  initials: string
  name: string
  plan: string
  amount: string
  tone: StampTone
  label: string
  color: string
}

const palette = ['#2747c9', '#6b4cf0', '#0f766e', '#c2410c', '#be185d', '#1d4ed8', '#7c3aed', '#047857']

const rows: Omit<SamplePayment, 'color'>[] = [
  { initials: 'BM', name: 'Bengkel Maju Jaya', plan: 'Servis bulanan', amount: 'Rp 450.000', tone: 'paid', label: 'Lunas' },
  { initials: 'SY', name: 'Studio Yoga Sanur', plan: 'Kelas tak terbatas', amount: 'Rp 320.000', tone: 'waiting', label: 'Menunggu bayar' },
  { initials: 'LB', name: 'Laundry Bersih', plan: 'Paket kiloan', amount: 'Rp 150.000', tone: 'paid', label: 'Lunas' },
  { initials: 'RP', name: 'Rina Pratiwi', plan: 'Biji kopi bulanan', amount: 'Rp 185.000', tone: 'paid', label: 'Lunas' },
  { initials: 'TA', name: 'Toko Buku Aksara', plan: 'Klub baca', amount: 'Rp 0', tone: 'info', label: 'Masa trial' },
  { initials: 'KG', name: 'Klinik Gigi Senyum', plan: 'Perawatan rutin', amount: 'Rp 600.000', tone: 'void', label: 'Gagal' },
  { initials: 'KM', name: 'Kos Melati', plan: 'Sewa kamar', amount: 'Rp 1.200.000', tone: 'paid', label: 'Lunas' },
  { initials: 'LC', name: 'Les Privat Cendekia', plan: 'Les mingguan', amount: 'Rp 275.000', tone: 'waiting', label: 'Menunggu bayar' },
  { initials: 'GK', name: 'Gym Kuat Sehat', plan: 'Membership', amount: 'Rp 350.000', tone: 'paid', label: 'Lunas' },
  { initials: 'KS', name: 'Katering Bu Sri', plan: 'Makan siang kantor', amount: 'Rp 900.000', tone: 'waiting', label: 'Menunggu bayar' },
  { initials: 'KL', name: 'Kursus Bahasa Lingua', plan: 'Kelas percakapan', amount: 'Rp 0', tone: 'info', label: 'Masa trial' },
  { initials: 'RT', name: 'Coworking Ruang Temu', plan: 'Hot desk', amount: 'Rp 750.000', tone: 'paid', label: 'Lunas' },
  { initials: 'SA', name: 'Salon Ayu', plan: 'Perawatan bulanan', amount: 'Rp 210.000', tone: 'paid', label: 'Lunas' },
  { initials: 'TS', name: 'Toko Tani Subur', plan: 'Pupuk berkala', amount: 'Rp 480.000', tone: 'void', label: 'Gagal' },
  { initials: 'PP', name: 'Penitipan Anak Pelangi', plan: 'Penitipan harian', amount: 'Rp 1.500.000', tone: 'paid', label: 'Lunas' },
  { initials: 'BJ', name: 'Bimbel Juara', plan: 'Persiapan ujian', amount: 'Rp 400.000', tone: 'waiting', label: 'Menunggu bayar' },
]

export const samplePayments: SamplePayment[] = rows.map((row, index) => ({
  ...row,
  color: palette[index % palette.length],
}))
