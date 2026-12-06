import { useRef, useState } from 'react'
import { AnimatePresence, motion, useMotionValueEvent, useScroll, useSpring } from 'motion/react'
import { CheckCircle2, Mail, RefreshCw } from 'lucide-react'
import StatusStamp from '../ui/StatusStamp'
import { example } from './data'
import { ease, Reveal, WordsReveal } from './motion'

const steps = [
  {
    title: 'Pelanggan mulai trial',
    body: `${example.customer} mencoba ${example.seller} paket Pro selama 14 hari. Langganannya langsung tercatat, belum ada tagihan.`,
  },
  {
    title: 'Invoice terbit sendiri',
    body: 'Saat trial berakhir, invoice dibuat otomatis lengkap dengan nomor, rincian paket, add-on, kupon, dan jatuh tempo.',
  },
  {
    title: 'Email tagihan terkirim',
    body: 'Pelanggan menerima email berisi invoice dan tautan pembayaran. Setiap pengiriman tercatat di dashboard.',
  },
  {
    title: 'Dibayar lewat Xendit atau Midtrans',
    body: 'Begitu pembayaran dikonfirmasi, invoice berubah menjadi lunas. Tidak ada yang perlu dicocokkan manual.',
  },
  {
    title: 'Bulan depan berulang',
    body: 'Langganan diperpanjang dan tagihan berikutnya sudah terjadwal. Dengan bayar otomatis tiap bulan, pelanggan tidak perlu membuka email lagi.',
  },
]

function TrialVisual() {
  const circumference = 2 * Math.PI * 38
  return (
    <div className="lp-visual">
      <div className="lp-visual-row">
        <div>
          <strong>{example.customer}</strong>
          <p className="lp-muted">{example.plan}</p>
        </div>
        <StatusStamp tone="info">Masa trial</StatusStamp>
      </div>
      <div className="lp-visual-row">
        <svg className="lp-ring" viewBox="0 0 92 92">
          <circle className="lp-ring-track" cx="46" cy="46" r="38" strokeWidth="7" fill="none" />
          <motion.circle
            className="lp-ring-fill"
            cx="46"
            cy="46"
            r="38"
            strokeWidth="7"
            fill="none"
            strokeLinecap="round"
            transform="rotate(-90 46 46)"
            strokeDasharray={circumference}
            initial={{ strokeDashoffset: circumference }}
            animate={{ strokeDashoffset: circumference * (1 - 10 / 14) }}
            transition={{ duration: 1.2, ease }}
          />
          <text className="lp-ring-text" x="46" y="48" textAnchor="middle">
            10
          </text>
          <text className="lp-ring-sub" x="46" y="62" textAnchor="middle">
            dari 14 hari
          </text>
        </svg>
        <div style={{ flex: 1 }}>
          <p className="lp-muted">Trial berakhir</p>
          <strong>15 Des 2026</strong>
          <p className="lp-muted" style={{ marginTop: 8 }}>
            Tagihan pertama
          </p>
          <strong className="lp-num">{example.totalLabel}</strong>
        </div>
      </div>
    </div>
  )
}

function InvoiceVisual() {
  const lines = [
    [example.plan, example.planPrice],
    [example.addon, example.addonPrice],
    [example.coupon, example.couponPrice],
  ]
  return (
    <div className="lp-visual">
      <div className="lp-visual-row">
        <strong>{example.seller}</strong>
        <motion.span
          className="lp-muted lp-num"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          transition={{ delay: 0.2 }}
        >
          {example.invoice}
        </motion.span>
      </div>
      {lines.map(([label, amount], index) => (
        <motion.div
          key={label}
          className="lp-visual-row"
          initial={{ opacity: 0, x: -16 }}
          animate={{ opacity: 1, x: 0 }}
          transition={{ duration: 0.5, ease, delay: 0.25 + index * 0.18 }}
        >
          <span>{label}</span>
          <span className="lp-num">{amount}</span>
        </motion.div>
      ))}
      <motion.div
        className="lp-visual-row"
        style={{ borderTop: '1px solid var(--lp-border)', paddingTop: 12 }}
        initial={{ opacity: 0 }}
        animate={{ opacity: 1 }}
        transition={{ delay: 0.9 }}
      >
        <strong>Total</strong>
        <strong className="lp-num">{example.totalLabel}</strong>
      </motion.div>
      <div className="lp-visual-row">
        <span className="lp-muted">Jatuh tempo 17 Des 2026</span>
        <StatusStamp tone="waiting">Menunggu bayar</StatusStamp>
      </div>
    </div>
  )
}

function EmailVisual() {
  return (
    <div className="lp-visual">
      <motion.div
        className="lp-mail"
        initial={{ opacity: 0, y: 30, rotate: -3 }}
        animate={{ opacity: 1, y: 0, rotate: 0 }}
        transition={{ type: 'spring', stiffness: 160, damping: 16 }}
      >
        <span className="lp-float-icon">
          <Mail size={16} />
        </span>
        <div>
          <strong style={{ fontSize: 14 }}>Invoice Desember dari {example.seller}</strong>
          <p className="lp-muted">
            Halo {example.customer}, tagihan langganan Anda sudah terbit sebesar {example.totalLabel}.
          </p>
          <span className="lp-mail-cta">Bayar sekarang</span>
        </div>
      </motion.div>
      <div className="lp-visual-row">
        <span className="lp-muted">Terkirim ke {example.email}, 15 Des 08.00</span>
        <StatusStamp tone="paid">Terkirim</StatusStamp>
      </div>
    </div>
  )
}

function PaidVisual() {
  return (
    <div className="lp-visual" style={{ alignItems: 'center', textAlign: 'center' }}>
      <svg className="lp-check" viewBox="0 0 64 64" fill="none">
        <motion.circle
          cx="32"
          cy="32"
          r="28"
          stroke="currentColor"
          strokeWidth="4"
          style={{ color: 'var(--lp-paid)' }}
          initial={{ pathLength: 0 }}
          animate={{ pathLength: 1 }}
          transition={{ duration: 0.6, ease }}
        />
        <motion.path
          d="M20 33 L28 41 L44 24"
          stroke="currentColor"
          strokeWidth="4.5"
          strokeLinecap="round"
          strokeLinejoin="round"
          style={{ color: 'var(--lp-paid)' }}
          initial={{ pathLength: 0 }}
          animate={{ pathLength: 1 }}
          transition={{ duration: 0.45, ease, delay: 0.5 }}
        />
      </svg>
      <div>
        <strong style={{ fontSize: 20 }} className="lp-num">
          {example.totalLabel} diterima
        </strong>
        <p className="lp-muted">Xendit, 15 Des pukul 10.12</p>
      </div>
      <motion.span
        initial={{ opacity: 0, scale: 1.8, rotate: -12 }}
        animate={{ opacity: 1, scale: 1, rotate: 0 }}
        transition={{ type: 'spring', stiffness: 400, damping: 16, delay: 0.8 }}
        style={{ display: 'inline-block' }}
      >
        <StatusStamp tone="paid" size="large">
          Lunas
        </StatusStamp>
      </motion.span>
    </div>
  )
}

function RenewVisual() {
  const months = [
    { label: 'Okt', state: 'paid' },
    { label: 'Nov', state: 'paid' },
    { label: 'Des', state: 'paid' },
    { label: 'Jan', state: 'next' },
  ]
  return (
    <div className="lp-visual">
      <div className="lp-months">
        {months.map((month, index) => (
          <motion.div
            key={month.label}
            className={`lp-month is-${month.state}`}
            initial={{ opacity: 0, y: 14 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.45, ease, delay: index * 0.12 }}
          >
            {month.state === 'paid' ? (
              <CheckCircle2 size={16} aria-hidden="true" />
            ) : (
              <motion.span
                style={{ display: 'inline-flex' }}
                animate={{ rotate: 360 }}
                transition={{ duration: 3, repeat: Infinity, ease: 'linear' }}
              >
                <RefreshCw size={16} aria-hidden="true" />
              </motion.span>
            )}
            {month.label}
          </motion.div>
        ))}
      </div>
      <div className="lp-visual-row">
        <span className="lp-muted">Tagihan berikutnya 15 Jan 2027, bayar otomatis</span>
        <StatusStamp tone="info">Terjadwal</StatusStamp>
      </div>
    </div>
  )
}

const visuals = [TrialVisual, InvoiceVisual, EmailVisual, PaidVisual, RenewVisual]

/**
 * On wide screens the whole section (heading, steps and the visual) is pinned
 * for one screen while the page scrolls through the five steps. The track is
 * one screen tall per step and carries a snap point per step, so one scroll
 * moves exactly one step. On small screens it is a plain
 * stacked list with each step's visual inline.
 */
export default function HowItWorks() {
  const trackRef = useRef<HTMLDivElement>(null)
  const [active, setActive] = useState(0)
  const { scrollYProgress } = useScroll({ target: trackRef, offset: ['start start', 'end end'] })
  const fill = useSpring(scrollYProgress, { stiffness: 120, damping: 24 })

  // The track is one screen per step, with a snap point at each screen, so
  // progress 0, 1/4, 2/4... lands exactly on a step.
  useMotionValueEvent(scrollYProgress, 'change', (latest) => {
    setActive(Math.min(steps.length - 1, Math.max(0, Math.round(latest * (steps.length - 1)))))
  })

  const ActiveVisual = visuals[active]

  return (
    <section id="cara-kerja" className="lp-how">
      <div ref={trackRef} className="lp-how-track">
        {steps.map((step, index) => (
          <span
            key={step.title}
            className="lp-how-snap"
            style={{ top: `${index * 100}vh` }}
            aria-hidden="true"
          />
        ))}
        <div className="lp-how-sticky">
          <div className="lp-wrap lp-how-inner">
            <div className="lp-section-head">
              <span className="lp-kicker">Cara kerja</span>
              <WordsReveal text="Satu langganan, dari trial sampai lunas" className="lp-h2" />
            </div>

            <div className="lp-how-grid">
              <div className="lp-steps">
                <span className="lp-steps-rail" aria-hidden="true" />
                <motion.span className="lp-steps-fill" style={{ scaleY: fill }} aria-hidden="true" />
                <ol className="lp-steps-list">
                  {steps.map((step, index) => {
                    const Visual = visuals[index]
                    const state = index === active ? 'is-active' : index < active ? 'is-done' : ''
                    return (
                      <li key={step.title} className={`lp-step ${state}`}>
                        <span className="lp-step-dot" aria-hidden="true" />
                        <h3 className="lp-step-title">{step.title}</h3>
                        <p className="lp-step-body">{step.body}</p>
                        <div className="lp-step-visual">
                          <Reveal>
                            <div className="lp-card" style={{ padding: 18 }}>
                              <Visual />
                            </div>
                          </Reveal>
                        </div>
                      </li>
                    )
                  })}
                </ol>
              </div>

              <div className="lp-stage" aria-hidden="true">
                <div className="lp-stage-glow" />
                <AnimatePresence mode="wait">
                  <motion.div
                    key={active}
                    className="lp-card lp-stage-card"
                    initial={{ opacity: 0, y: 30, scale: 0.97 }}
                    animate={{ opacity: 1, y: 0, scale: 1 }}
                    exit={{ opacity: 0, y: -24, scale: 0.97 }}
                    transition={{ duration: 0.4, ease }}
                  >
                    <p className="lp-stage-step">
                      Langkah {active + 1} dari {steps.length}
                    </p>
                    <div style={{ marginTop: 14 }}>
                      <ActiveVisual />
                    </div>
                  </motion.div>
                </AnimatePresence>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
