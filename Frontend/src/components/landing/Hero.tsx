import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import { ArrowRight, CreditCard, FileText, Mail } from 'lucide-react'
import StatusStamp from '../ui/StatusStamp'
import { example } from './data'
import { ease, RotatingWord } from './motion'
import DashboardWindow from './DashboardWindow'

/** Invoice life in the hero: issued, then emailed, then paid, on a loop. */
type Phase = 0 | 1 | 2

function useInvoicePhase(): Phase {
  const reduce = useReducedMotion()
  const [phase, setPhase] = useState<Phase>(0)

  useEffect(() => {
    if (reduce) return
    const timer = window.setInterval(() => setPhase((value) => ((value + 1) % 3) as Phase), 2600)
    return () => window.clearInterval(timer)
  }, [reduce])

  return reduce ? 2 : phase
}

/** Wide curved bands in brand blue and amber, leaving past the right edge. */
function Ribbon() {
  return (
    <svg className="lp-ribbon" viewBox="0 0 800 900" preserveAspectRatio="none" aria-hidden="true">
      <defs>
        <linearGradient id="lp-ribbon-a" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#7f9cff" />
          <stop offset="0.55" stopColor="#2747c9" />
          <stop offset="1" stopColor="#1d379f" />
        </linearGradient>
        <linearGradient id="lp-ribbon-b" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#ffd27a" />
          <stop offset="1" stopColor="#f59e0b" />
        </linearGradient>
        <linearGradient id="lp-ribbon-c" x1="1" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#c7d3ff" />
          <stop offset="1" stopColor="#5b7cff" />
        </linearGradient>
      </defs>
      <path
        className="lp-ribbon-band is-3"
        d="M520 0 C 430 220, 470 430, 640 620 C 720 710, 760 800, 800 900 L800 0 Z"
        fill="url(#lp-ribbon-c)"
        opacity="0.55"
      />
      <path
        className="lp-ribbon-band"
        d="M360 0 C 300 260, 420 470, 600 640 C 690 725, 740 820, 760 900 L860 900 L860 0 Z"
        fill="url(#lp-ribbon-a)"
        opacity="0.92"
      />
      <path
        className="lp-ribbon-band is-2"
        d="M610 0 C 560 170, 600 330, 720 470 C 770 530, 800 600, 820 680 L860 680 L860 0 Z"
        fill="url(#lp-ribbon-b)"
        opacity="0.9"
      />
    </svg>
  )
}

function HeroInvoice() {
  const phase = useInvoicePhase()
  const paid = phase === 2

  return (
    <div className="lp-hero-visual" aria-hidden="true">
      <motion.div
        className="lp-hero-dash"
        initial={{ opacity: 0, x: 40 }}
        animate={{ opacity: 1, x: 0 }}
        transition={{ duration: 0.9, ease, delay: 0.2 }}
      >
        <DashboardWindow view="ringkasan" compact />
      </motion.div>
      <motion.div
        initial={{ opacity: 0, y: 32 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.9, ease, delay: 0.3 }}
        className="lp-card lp-invoice"
      >
        <div className="lp-invoice-head">
          <div>
            <p className="lp-invoice-biz">{example.seller}</p>
            <p className="lp-muted">Tagihan untuk {example.customer}</p>
          </div>
          <div className="lp-invoice-num">
            <p className="lp-muted">Invoice</p>
            <strong className="lp-num">{example.invoice}</strong>
          </div>
        </div>

        <div className="lp-invoice-lines">
          <div className="lp-invoice-line">
            <span>{example.plan}</span>
            <span className="lp-num">{example.planPrice}</span>
          </div>
          <div className="lp-invoice-line">
            <span>{example.addon}</span>
            <span className="lp-num">{example.addonPrice}</span>
          </div>
          <div className="lp-invoice-line">
            <span>{example.coupon}</span>
            <span className="lp-num">{example.couponPrice}</span>
          </div>
          <div className="lp-invoice-total">
            <span className="lp-muted">Total, jatuh tempo 17 Des</span>
            <strong className="lp-num">{example.totalLabel}</strong>
          </div>
        </div>

        <div className="lp-invoice-events">
          <p className="lp-event is-on">
            <FileText size={15} />
            <span>Invoice terbit otomatis, 15 Des</span>
          </p>
          <p className={`lp-event ${phase >= 1 ? 'is-on' : ''}`}>
            <Mail size={15} />
            <span>Email terkirim ke {example.email}</span>
          </p>
          <p className={`lp-event ${paid ? 'is-on' : ''}`}>
            <CreditCard size={15} />
            <span>Dibayar dengan kartu kredit, 10.12</span>
          </p>
        </div>

        <div className="lp-invoice-foot">
          <span className="lp-muted">Status</span>
          <AnimatePresence mode="wait" initial={false}>
            <motion.span
              key={paid ? 'paid' : 'waiting'}
              initial={{ opacity: 0, scale: 0.9 }}
              animate={{ opacity: 1, scale: 1 }}
              exit={{ opacity: 0, scale: 0.95 }}
              transition={{ duration: 0.2, ease }}
              style={{ display: 'inline-block' }}
            >
              <StatusStamp tone={paid ? 'paid' : 'waiting'} size="large">
                {paid ? 'Lunas' : 'Menunggu bayar'}
              </StatusStamp>
            </motion.span>
          </AnimatePresence>
        </div>
      </motion.div>
    </div>
  )
}

function rise(delay: number) {
  return {
    initial: { opacity: 0, y: 18 },
    animate: { opacity: 1, y: 0 },
    transition: { duration: 0.7, ease, delay },
  }
}

export default function Hero() {
  return (
    <section className="lp-hero">
      <div className="lp-grid" aria-hidden="true" />
      <Ribbon />

      <div className="lp-wrap lp-hero-grid">
        <div className="lp-hero-copy">
          <motion.h1
            className="lp-h1"
            aria-label="Tagihan langganan yang terbit, terkirim, dan lunas sendiri."
            {...rise(0.05)}
          >
            <span aria-hidden="true">
              Tagihan langganan yang{' '}
              <RotatingWord words={['terbit sendiri.', 'terkirim sendiri.', 'lunas sendiri.']} />
            </span>
          </motion.h1>

          <motion.div className="lp-hero-actions" {...rise(0.18)}>
            <Link to="/register" className="lp-btn is-primary">
              Daftarkan bisnis <ArrowRight size={17} aria-hidden="true" />
            </Link>
            <a href="#cara-kerja" className="lp-btn is-ghost">
              Lihat cara kerjanya
            </a>
          </motion.div>

          <motion.p className="lp-hero-note" {...rise(0.28)}>
            <CreditCard size={16} aria-hidden="true" />
            Pelanggan membayar dengan kartu kredit lewat Xendit atau Midtrans.
          </motion.p>
        </div>

        <HeroInvoice />
      </div>
    </section>
  )
}
