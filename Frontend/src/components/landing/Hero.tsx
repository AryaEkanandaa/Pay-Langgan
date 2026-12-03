import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import { ArrowRight, CheckCircle2, CreditCard, FileText, Mail, ShieldCheck, TrendingUp } from 'lucide-react'
import StatusStamp from '../ui/StatusStamp'
import { CountUp, ease, Magnetic, RotatingWord, Tilt } from './motion'

/** Invoice life in the hero: issued, then emailed, then paid, on a loop. */
type Phase = 0 | 1 | 2

const phaseStamp = {
  0: { tone: 'waiting', label: 'Menunggu bayar' },
  1: { tone: 'waiting', label: 'Menunggu bayar' },
  2: { tone: 'paid', label: 'Lunas' },
} as const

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

function float(delay: number) {
  return {
    animate: { y: [0, -9, 0] },
    transition: { duration: 5.5, repeat: Infinity, ease: 'easeInOut' as const, delay },
  }
}

function HeroInvoice() {
  const phase = useInvoicePhase()
  const stamp = phaseStamp[phase]

  return (
    <div className="lp-hero-visual" aria-hidden="true">
      <Tilt>
        <motion.div
          initial={{ opacity: 0, y: 40, rotateX: 14 }}
          animate={{ opacity: 1, y: 0, rotateX: 0 }}
          transition={{ duration: 1, ease, delay: 0.35 }}
          className="lp-card lp-invoice"
        >
          <div className="lp-invoice-head">
            <div>
              <p className="lp-invoice-biz">Kopi Senja</p>
              <p className="lp-muted">Tagihan untuk Rina Pratiwi</p>
            </div>
            <div className="lp-invoice-num">
              <p className="lp-muted">Invoice</p>
              <strong className="lp-num">INV-202612-0142</strong>
            </div>
          </div>

          <div className="lp-invoice-lines">
            <div className="lp-invoice-line">
              <span>Paket biji kopi bulanan</span>
              <span className="lp-num">Rp 185.000</span>
            </div>
            <div className="lp-invoice-line">
              <span>Add-on gilingan halus</span>
              <span className="lp-num">Rp 20.000</span>
            </div>
            <div className="lp-invoice-line">
              <span>Kupon PELANGGANBARU</span>
              <span className="lp-num">-Rp 20.000</span>
            </div>
            <div className="lp-invoice-total">
              <span className="lp-muted">Total, jatuh tempo 17 Des</span>
              <strong className="lp-num">
                <CountUp to={185000} prefix="Rp " duration={1.8} />
              </strong>
            </div>
          </div>

          <div className="lp-invoice-events">
            <p className="lp-event is-on">
              <FileText size={15} />
              <span>Invoice terbit otomatis, 15 Des</span>
            </p>
            <p className={`lp-event ${phase >= 1 ? 'is-on' : ''}`}>
              <Mail size={15} />
              <span>Email terkirim ke rina@kopisenja.id</span>
            </p>
            <p className={`lp-event ${phase >= 2 ? 'is-on' : ''}`}>
              <CreditCard size={15} />
              <span>Dibayar lewat Xendit, 10.12</span>
            </p>
          </div>

          <div className="lp-invoice-foot">
            <span className="lp-muted">Status</span>
            <AnimatePresence mode="wait" initial={false}>
              <motion.span
                key={stamp.label}
                initial={{ opacity: 0, scale: 1.9, rotate: -14 }}
                animate={{ opacity: 1, scale: 1, rotate: 0 }}
                exit={{ opacity: 0, scale: 0.8 }}
                transition={{ type: 'spring', stiffness: 420, damping: 18 }}
                style={{ display: 'inline-block' }}
              >
                <StatusStamp tone={stamp.tone} size="large">
                  {stamp.label}
                </StatusStamp>
              </motion.span>
            </AnimatePresence>
          </div>
        </motion.div>

        <motion.div
          className="lp-card lp-float is-email"
          initial={{ opacity: 0, x: -24 }}
          animate={{ opacity: 1, x: 0 }}
          transition={{ duration: 0.8, ease, delay: 0.9 }}
        >
          <motion.div style={{ display: 'flex', alignItems: 'center', gap: 10 }} {...float(0)}>
            <span className="lp-float-icon">
              <Mail size={16} />
            </span>
            <span>
              <strong>Email tagihan terkirim</strong>
              <span className="lp-muted">Pengingat otomatis H-3</span>
            </span>
          </motion.div>
        </motion.div>

        <motion.div
          className="lp-card lp-float is-chart"
          initial={{ opacity: 0, x: 24 }}
          animate={{ opacity: 1, x: 0 }}
          transition={{ duration: 0.8, ease, delay: 1.1 }}
        >
          <span className="lp-muted" style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
            <TrendingUp size={14} /> Pendapatan berulang
          </span>
          <svg className="lp-spark" viewBox="0 0 120 40" fill="none">
            <defs>
              <linearGradient id="lp-spark-fill" x1="0" x2="0" y1="0" y2="1">
                <stop offset="0%" stopColor="#5b7cff" stopOpacity="0.35" />
                <stop offset="100%" stopColor="#5b7cff" stopOpacity="0" />
              </linearGradient>
            </defs>
            <motion.path
              d="M0 34 L15 30 L30 31 L45 24 L60 26 L75 17 L90 18 L105 9 L120 4 L120 40 L0 40 Z"
              fill="url(#lp-spark-fill)"
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              transition={{ delay: 2, duration: 0.6 }}
            />
            <motion.path
              d="M0 34 L15 30 L30 31 L45 24 L60 26 L75 17 L90 18 L105 9 L120 4"
              stroke="#5b7cff"
              strokeWidth="2.5"
              strokeLinecap="round"
              strokeLinejoin="round"
              initial={{ pathLength: 0 }}
              animate={{ pathLength: 1 }}
              transition={{ delay: 1.3, duration: 1.4, ease: 'easeInOut' }}
            />
          </svg>
          <strong className="lp-num">+18% bulan ini</strong>
        </motion.div>

        <AnimatePresence>
          {phase === 2 && (
            <motion.div
              className="lp-card lp-float is-paid"
              initial={{ opacity: 0, y: 18, scale: 0.92 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 10, scale: 0.96 }}
              transition={{ duration: 0.45, ease }}
            >
              <span className="lp-float-icon is-paid">
                <CheckCircle2 size={17} />
              </span>
              <span>
                <strong>Pembayaran diterima</strong>
                <span className="lp-muted lp-num">+Rp 185.000 via Xendit</span>
              </span>
            </motion.div>
          )}
        </AnimatePresence>
      </Tilt>
    </div>
  )
}

export default function Hero() {
  return (
    <section className="lp-hero">
      <div className="lp-backdrop" aria-hidden="true">
        <div className="lp-grid" />
        <span className="lp-glow is-1" />
        <span className="lp-glow is-2" />
      </div>

      <div className="lp-wrap lp-hero-grid">
        <div className="lp-hero-copy">
          <motion.span
            className="lp-badge"
            initial={{ opacity: 0, y: 12 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.6, ease }}
          >
            <span className="lp-badge-dot">Baru</span>
            Debit otomatis untuk langganan kartu
          </motion.span>

          <h1 className="lp-h1" aria-label="Tagihan langganan yang terbit, terkirim, dan lunas sendiri.">
            <motion.span
              aria-hidden="true"
              style={{ display: 'block' }}
              initial={{ opacity: 0, y: 24 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.8, ease, delay: 0.1 }}
            >
              Tagihan langganan yang
            </motion.span>
            <motion.span
              aria-hidden="true"
              style={{ display: 'block' }}
              initial={{ opacity: 0, y: 24 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.8, ease, delay: 0.22 }}
            >
              <RotatingWord words={['terbit sendiri.', 'terkirim sendiri.', 'lunas sendiri.']} />
            </motion.span>
          </h1>

          <motion.p
            className="lp-lead"
            initial={{ opacity: 0, y: 20 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.8, ease, delay: 0.35 }}
          >
            Atur produk dan paket sekali. Setiap periode, PayLanggan membuat invoice, mengirimkannya ke email
            pelanggan, dan mencatat pembayaran dari Xendit atau Midtrans. Anda tinggal melihat siapa yang sudah lunas.
          </motion.p>

          <motion.div
            className="lp-hero-actions"
            initial={{ opacity: 0, y: 20 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.8, ease, delay: 0.48 }}
          >
            <Magnetic>
              <Link to="/register" className="lp-btn is-primary">
                Daftarkan bisnis <ArrowRight size={17} aria-hidden="true" />
              </Link>
            </Magnetic>
            <a href="#cara-kerja" className="lp-btn is-ghost">
              Lihat cara kerjanya
            </a>
          </motion.div>

          <motion.div
            className="lp-hero-trust"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            transition={{ duration: 0.8, delay: 0.7 }}
          >
            <span>
              <CheckCircle2 size={15} aria-hidden="true" /> Xendit dan Midtrans
            </span>
            <span>
              <CheckCircle2 size={15} aria-hidden="true" /> Invoice dan email otomatis
            </span>
            <span>
              <ShieldCheck size={15} aria-hidden="true" /> Data bisnis terisolasi
            </span>
          </motion.div>
        </div>

        <HeroInvoice />
      </div>
    </section>
  )
}
