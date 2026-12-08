import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { motion } from 'motion/react'
import { ArrowRight, Check } from 'lucide-react'
import { CountUp, ease, Magnetic, Reveal, WordsReveal } from './motion'
import BusinessMarquee from './PaymentMarquee'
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
  return (
    <section id="harga" className="lp-pricing lp-snap">
      <div className="lp-wrap">
        <div className="lp-section-head is-center">
          <span className="lp-kicker">Harga</span>
          <WordsReveal text="Satu paket, semua fitur" className="lp-h2" />
          <Reveal delay={0.2}>
            <p className="lp-lead">Tanpa biaya per pelanggan dan tanpa tingkatan paket yang membingungkan.</p>
          </Reveal>
        </div>

        <Reveal y={40}>
          <div className="lp-price-shell">
            <div className="lp-price-card">
              <div>
                <p className="lp-h3">{plan.name}</p>
                <p className="lp-price">
                  <strong className="lp-num">
                    <CountUp key={plan.monthly_price} to={plan.monthly_price} prefix="Rp " duration={1.6} />
                  </strong>
                  <span className="lp-muted">per bulan</span>
                </p>
                <p className="lp-body">
                  {trial ? `Coba gratis ${plan.trial_days} hari tanpa kartu. ` : ''}Untuk setiap bisnis. Dibayar dari dashboard, dan perpanjangan otomatis bisa dihentikan kapan saja.
                </p>
                <div style={{ marginTop: 28 }}>
                  <Magnetic>
                    <Link to="/register" className="lp-btn is-primary">
                      {trial ? `Coba gratis ${plan.trial_days} hari` : 'Daftarkan bisnis'} <ArrowRight size={17} aria-hidden="true" />
                    </Link>
                  </Magnetic>
                </div>
              </div>

              <motion.ul
                className="lp-included"
                initial="hidden"
                whileInView="shown"
                viewport={{ once: true, margin: '-40px' }}
                transition={{ staggerChildren: 0.08, delayChildren: 0.3 }}
              >
                {included.map((item) => (
                  <motion.li
                    key={item}
                    variants={{
                      hidden: { opacity: 0, x: 16 },
                      shown: { opacity: 1, x: 0, transition: { duration: 0.45, ease } },
                    }}
                  >
                    <motion.span
                      className="lp-included-check"
                      aria-hidden="true"
                      variants={{
                        hidden: { scale: 0 },
                        shown: { scale: 1, transition: { type: 'spring', stiffness: 400, damping: 14 } },
                      }}
                    >
                      <Check size={14} strokeWidth={3} />
                    </motion.span>
                    <span>{item}</span>
                  </motion.li>
                ))}
              </motion.ul>
            </div>
          </div>
        </Reveal>
      </div>
      <Reveal delay={0.2}>
        <BusinessMarquee />
      </Reveal>
    </section>
  )
}
