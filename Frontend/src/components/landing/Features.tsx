import type { ReactNode } from 'react'
import { motion } from 'motion/react'
import { CreditCard, Lock, ShieldCheck } from 'lucide-react'
import StatusStamp from '../ui/StatusStamp'
import { example } from './data'
import { ease, Reveal } from './motion'

type Tint = 'blue' | 'amber' | 'slate'

/** A bento tile: a two-tone sentence on top, a product screen on a tinted floor below. */
function Tile({
  className = '',
  lead,
  rest,
  tint = 'blue',
  index,
  children,
}: {
  className?: string
  lead: string
  rest: string
  tint?: Tint
  index: number
  children: ReactNode
}) {
  return (
    <motion.div
      className={className}
      initial={{ opacity: 0, y: 24 }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, margin: '-60px' }}
      transition={{ duration: 0.6, ease, delay: (index % 3) * 0.08 }}
    >
      <article className="lp-tile">
        <h3 className="lp-tile-text">
          {lead} <span className="lp-tone">{rest}</span>
        </h3>
        <div className={`lp-tile-art ${tint === 'blue' ? '' : `is-${tint}`}`} aria-hidden="true">
          {children}
        </div>
      </article>
    </motion.div>
  )
}

const revenueBars = [38, 44, 49, 53, 60, 63, 70, 74, 80, 86, 93, 100]

const invoices = [
  { number: example.invoice, customer: example.customer, amount: example.totalLabel, tone: 'paid', label: 'Lunas' },
  { number: 'INV-202612-0141', customer: 'CV Maju Bersama', amount: 'Rp 899.000', tone: 'waiting', label: 'Menunggu bayar' },
  { number: 'INV-202612-0140', customer: 'Apotek Sehat Selalu', amount: 'Rp 349.000', tone: 'void', label: 'Gagal' },
] as const

const roles = [
  { role: 'Admin', sees: 'Semua bagian' },
  { role: 'Sales', sees: 'Pelanggan dan langganan' },
  { role: 'Finance', sees: 'Invoice dan pembayaran' },
]

export default function Features() {
  return (
    <section id="fitur" className="lp-section">
      <div className="lp-wrap">
        <Reveal className="lp-section-head">
          <h2 className="lp-h2">
            Satu dashboard untuk seluruh tagihan langganan.{' '}
            <span className="lp-tone">Dari paket dan pelanggan sampai laporan pendapatan, semuanya tersambung.</span>
          </h2>
        </Reveal>

        <div className="lp-bento">
          <Tile
            index={0}
            className="is-wide"
            lead="Invoice terbit otomatis."
            rest="Bernomor, lengkap dengan add-on dan kupon, lalu terkirim ke email pelanggan setiap periode."
          >
            <div className="lp-screen">
              <p className="lp-screen-title">Invoice Desember</p>
              <div className="lp-rows">
                {invoices.map((item) => (
                  <div key={item.number} className="lp-row">
                    <span className="lp-row-main">
                      <strong>{item.customer}</strong>
                      <span className="lp-muted lp-num">
                        {item.number}, {item.amount}
                      </span>
                    </span>
                    <StatusStamp tone={item.tone}>{item.label}</StatusStamp>
                  </div>
                ))}
              </div>
            </div>
          </Tile>

          <Tile index={1} tint="slate" lead="Pendapatan bulanan." rest="Laporan berulang yang bisa diunduh.">
            <div className="lp-screen">
              <p className="lp-muted">Pendapatan bulan ini</p>
              <p className="lp-big lp-num">Rp 18.450.000</p>
              <div className="lp-bars">
                {revenueBars.map((height, index) => (
                  <motion.span
                    key={index}
                    style={{ height: `${height}%` }}
                    initial={{ scaleY: 0 }}
                    whileInView={{ scaleY: 1 }}
                    viewport={{ once: true }}
                    transition={{ duration: 0.5, ease, delay: 0.15 + index * 0.04 }}
                  />
                ))}
              </div>
            </div>
          </Tile>

          <Tile
            index={2}
            tint="amber"
            lead="Checkout di website Anda."
            rest="Pasang tombol bayar, pelanggan berlangganan dengan kartu kredit."
          >
            <div className="lp-screen">
              <p className="lp-screen-title">{example.plan}</p>
              <p className="lp-muted" style={{ marginBottom: 12 }}>
                {example.planPrice} per bulan
              </p>
              <div className="lp-field">
                <CreditCard size={16} />
                <span className="lp-num">4242 4242 4242 4242</span>
              </div>
              <div className="lp-pay-btn">Bayar {example.planPrice}</div>
            </div>
          </Tile>

          <Tile
            index={3}
            lead="Portal pelanggan."
            rest="Pelanggan masuk lewat tautan email, melihat tagihan, dan melanjutkan pembayaran."
          >
            <div className="lp-screen">
              <p className="lp-screen-title">Langganan Anda</p>
              <div className="lp-rows">
                <div className="lp-row">
                  <span className="lp-row-main">
                    <strong>{example.plan}</strong>
                    <span className="lp-muted">Tagihan berikutnya 15 Jan 2027</span>
                  </span>
                  <StatusStamp tone="paid">Aktif</StatusStamp>
                </div>
                <div className="lp-row">
                  <span className="lp-row-main">
                    <strong className="lp-num">{example.invoice}</strong>
                    <span className="lp-muted lp-num">{example.totalLabel}</span>
                  </span>
                  <StatusStamp tone="waiting">Menunggu bayar</StatusStamp>
                </div>
              </div>
            </div>
          </Tile>

          <Tile
            index={4}
            tint="slate"
            lead="Tim dengan peran."
            rest="Setiap anggota hanya melihat bagian yang menjadi tugasnya."
          >
            <div className="lp-screen">
              <div className="lp-rows">
                {roles.map((item) => (
                  <div key={item.role} className="lp-row">
                    <span className="lp-role">{item.role}</span>
                    <span className="lp-muted">{item.sees}</span>
                  </div>
                ))}
              </div>
            </div>
          </Tile>

          <motion.div
            className="is-full"
            initial={{ opacity: 0, y: 24 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={{ once: true, margin: '-60px' }}
            transition={{ duration: 0.6, ease }}
          >
            <article className="lp-tile is-split">
              <h3 className="lp-tile-text">
                Data setiap bisnis terpisah sepenuhnya.{' '}
                <span className="lp-tone">
                  Pelanggan, invoice, dan pembayaran milik satu bisnis tidak pernah bisa dilihat bisnis lain. Pemisahannya
                  dijaga sistem di setiap akses.
                </span>
              </h3>
              <div className="lp-tile-art is-slate" aria-hidden="true">
                <div className="lp-sep">
                  <div className="lp-sep-panel">
                    <p>Bisnis Anda</p>
                    <ul>
                      {['Toko Sinar Jaya', 'Apotek Sehat', 'Warung Berkah'].map((row) => (
                        <li key={row}>{row}</li>
                      ))}
                    </ul>
                  </div>
                  <div className="lp-sep-wall">
                    <span>
                      <ShieldCheck size={16} />
                    </span>
                  </div>
                  <div className="lp-sep-panel is-other">
                    <p>Bisnis lain</p>
                    <ul>
                      {[72, 96, 64].map((width) => (
                        <li key={width}>
                          <span className="lp-skeleton" style={{ width }} />
                        </li>
                      ))}
                    </ul>
                    <span className="lp-sep-lock">
                      <Lock size={15} /> Tidak bisa diakses
                    </span>
                  </div>
                </div>
              </div>
            </article>
          </motion.div>
        </div>
      </div>
    </section>
  )
}
