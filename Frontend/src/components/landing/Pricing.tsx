import { Link } from 'react-router-dom'
import { motion } from 'motion/react'
import { ArrowRight, Check } from 'lucide-react'
import { CountUp, ease, Magnetic, Reveal, WordsReveal } from './motion'
import BusinessMarquee from './PaymentMarquee'

const included = [
  'Katalog layanan, produk, paket, dan add-on',
  'Pelanggan dan langganan tanpa batas',
  'Invoice dan email tagihan otomatis',
  'Pembayaran lewat Xendit dan Midtrans',
  'Kupon, trial, dan bayar otomatis tiap bulan',
  'Halaman bayar untuk pelanggan, bisa dipasang di situs Anda',
  'Laporan pendapatan yang bisa diunduh',
  'Tim dengan peran Admin, Sales, dan Finance',
]

export default function Pricing() {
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
                <p className="lp-h3">PayLanggan</p>
                <p className="lp-price">
                  <strong className="lp-num">
                    <CountUp to={300000} prefix="Rp " duration={1.6} />
                  </strong>
                  <span className="lp-muted">per bulan</span>
                </p>
                <p className="lp-body">
                  Untuk setiap bisnis. Dibayar dari dashboard, dan perpanjangan otomatis bisa dihentikan kapan saja.
                </p>
                <div style={{ marginTop: 28 }}>
                  <Magnetic>
                    <Link to="/register" className="lp-btn is-primary">
                      Daftarkan bisnis <ArrowRight size={17} aria-hidden="true" />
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
