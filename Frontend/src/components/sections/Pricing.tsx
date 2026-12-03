import { Link } from 'react-router-dom'
import { Check, ShieldCheck } from 'lucide-react'

const included = [
  'Katalog layanan, produk, paket, dan add-on',
  'Pelanggan dan langganan tanpa batas',
  'Invoice dan email tagihan otomatis',
  'Pembayaran lewat Xendit dan Midtrans',
  'Kupon, trial, dan debit otomatis',
  'Portal pelanggan dan checkout di situs Anda',
  'Laporan pendapatan dan ekspor PDF',
  'Tim dengan peran Admin, Sales, dan Finance',
]

export default function Pricing() {
  return (
    <section id="harga" className="lp-section lp-screen">
      <div className="lp-wrap">
        <div className="lp-security">
          <ShieldCheck aria-hidden="true" size={22} />
          <p>
            <strong>Data setiap bisnis dipisah di tingkat database.</strong> Setiap
            permintaan hanya bisa membaca data milik bisnisnya sendiri, dijaga oleh
            Row Level Security PostgreSQL.
          </p>
        </div>

        <div className="lp-pricing">
          <div className="lp-pricing-main">
            <h2 className="lp-h2">Satu paket, semua fitur</h2>
            <p className="lp-price">
              <span className="lp-num">Rp 300.000</span>
            </p>
            <p className="lp-body">per bulan untuk setiap bisnis. Dibayar dari dashboard, dan perpanjangan otomatis bisa dihentikan kapan saja.</p>
            <Link to="/register" className="lp-btn is-brand">
              Daftarkan bisnis
            </Link>
          </div>
          <ul className="lp-included">
            {included.map((item) => (
              <li key={item}>
                <Check aria-hidden="true" size={17} />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </section>
  )
}
