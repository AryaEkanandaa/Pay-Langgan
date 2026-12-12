import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ArrowRight, Check } from 'lucide-react'
import { Reveal } from './motion'
import { formatCurrency } from '../../lib/format'
import { getPublicPlatformPlans, type PublicPlatformPlan } from '../../lib/api'

// Shown until the plan list arrives, and when it cannot be loaded.
const fallbackIncluded = [
  'Katalog layanan, produk, paket, dan add-on',
  'Pelanggan dan langganan tanpa batas',
  'Invoice dan email tagihan otomatis',
  'Pembayaran lewat Xendit dan Midtrans',
  'Kupon, trial, dan bayar otomatis tiap bulan',
  'Halaman bayar untuk pelanggan, bisa dipasang di situs Anda',
  'Laporan pendapatan yang bisa diunduh',
  'Tim dengan peran Admin, Sales, dan Finance',
]

const fallbackPlan: PublicPlatformPlan = {
  code: 'paylanggan_monthly', name: 'PayLanggan', monthly_price: 300000, trial_days: 7,
  landing_features: fallbackIncluded, pending_price: null, pending_price_effective_at: null,
}

export default function Pricing() {
  const [plan, setPlan] = useState<PublicPlatformPlan>(fallbackPlan)
  useEffect(() => {
    let cancelled = false
    getPublicPlatformPlans()
      .then((plans) => { if (!cancelled && plans[0]) setPlan(plans[0]) })
      .catch(() => { /* keep the fallback */ })
    return () => { cancelled = true }
  }, [])
  const included = plan.landing_features.length ? plan.landing_features : fallbackIncluded
  const trial = plan.trial_days > 0
  const price = formatCurrency(plan.monthly_price)
  return (
    <section id="harga" className="lp-section lp-pricing">
      <div className="lp-wrap">
        <Reveal className="lp-section-head">
          <h2 className="lp-h2">
            Satu paket, semua fitur.{' '}
            <span className="lp-tone">Tanpa biaya per pelanggan dan tanpa tingkatan paket yang membingungkan.</span>
          </h2>
        </Reveal>

        <Reveal delay={0.1}>
          <div className="lp-price-shell">
            <div className="lp-price-card">
              <div>
                <p className="lp-h3">{plan.name}</p>
                <p className="lp-price">
                  <strong className="lp-num">{price}</strong>
                  <span className="lp-muted">per bulan</span>
                </p>
                <p className="lp-body">
                  {trial ? `Coba gratis ${plan.trial_days} hari tanpa kartu. ` : ''}Untuk setiap bisnis. Dibayar dari dashboard, dan perpanjangan otomatis bisa dihentikan kapan saja.
                </p>
                <div style={{ marginTop: 28 }}>
                  <Link to="/register" className="lp-btn is-primary">
                    {trial ? `Coba gratis ${plan.trial_days} hari` : 'Daftarkan bisnis'} <ArrowRight size={17} aria-hidden="true" />
                  </Link>
                </div>
              </div>

              <ul className="lp-included">
                {included.map((item) => (
                  <li key={item}>
                    <Check size={16} strokeWidth={2.5} aria-hidden="true" />
                    <span>{item}</span>
                  </li>
                ))}
              </ul>
            </div>
          </div>
        </Reveal>
      </div>
    </section>
  )
}
