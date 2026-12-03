import { Fragment, type ReactNode } from 'react'
import { motion } from 'motion/react'
import StatusStamp from '../ui/StatusStamp'
import { example } from './data'
import { CountUp, ease, SpotlightCard, WordsReveal } from './motion'
import SeparationVisual from './Security'

function Tile({
  className,
  title,
  body,
  index,
  children,
}: {
  className: string
  title: string
  body: string
  index: number
  children: ReactNode
}) {
  return (
    <motion.div
      className={className}
      initial={{ opacity: 0, y: 32 }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, margin: '-60px' }}
      transition={{ duration: 0.7, ease, delay: (index % 3) * 0.1 }}
    >
      <SpotlightCard className="lp-card lp-tile">
        <div>
          <h3 className="lp-h3">{title}</h3>
          <p className="lp-body" style={{ marginTop: 6 }}>
            {body}
          </p>
        </div>
        <div className="lp-tile-ui">{children}</div>
      </SpotlightCard>
    </motion.div>
  )
}

/** List rows that slide in one after another when the tile comes into view. */
function StaggerList({ children }: { children: ReactNode[] }) {
  return (
    <motion.ul
      className="lp-list"
      initial="hidden"
      whileInView="shown"
      viewport={{ once: true, margin: '-40px' }}
      transition={{ staggerChildren: 0.14, delayChildren: 0.3 }}
    >
      {children.map((child, index) => (
        <motion.li
          key={index}
          className="lp-list-item"
          variants={{
            hidden: { opacity: 0, x: -18 },
            shown: { opacity: 1, x: 0, transition: { duration: 0.5, ease } },
          }}
        >
          {child}
        </motion.li>
      ))}
    </motion.ul>
  )
}

const revenueBars = [38, 44, 49, 53, 60, 63, 70, 74, 80, 86, 93, 100]

const roles = [
  { role: 'Admin', sees: 'Semua bagian' },
  { role: 'Sales', sees: 'Pelanggan dan langganan' },
  { role: 'Finance', sees: 'Invoice dan pembayaran' },
]

export default function Features() {
  return (
    <section id="fitur" className="lp-features lp-snap">
      <div className="lp-wrap">
        <div className="lp-section-head">
          <span className="lp-kicker">Fitur</span>
          <WordsReveal text="Semua yang Anda kelola, dari satu dashboard" className="lp-h2" />
        </div>

        <div className="lp-bento">
          <Tile
            index={0}
            className="lp-tile-cell is-span-2"
            title="Detail langganan"
            body="Tambah add-on, pasang kupon, jeda, atau batalkan langganan dari satu halaman."
          >
            <div className="lp-sub-panel">
              <div className="lp-sub-head">
                <div>
                  <strong>{example.customer}</strong>
                  <p className="lp-muted">
                    {example.plan}, {example.planPrice} per bulan
                  </p>
                </div>
                <StatusStamp tone="paid">Aktif</StatusStamp>
              </div>
              <dl className="lp-sub-rows">
                <div>
                  <dt>Tagihan berikutnya</dt>
                  <dd className="lp-num">15 Jan 2027, Rp 649.000</dd>
                </div>
                <div>
                  <dt>Add-on</dt>
                  <dd>{example.addon}, 1</dd>
                </div>
                <div>
                  <dt>Kupon</dt>
                  <dd>HEMAT20, hemat Rp 100.000 bulan pertama</dd>
                </div>
                <div>
                  <dt>Bayar otomatis</dt>
                  <dd>Aktif, kartu berakhiran 4242</dd>
                </div>
              </dl>
              <div className="lp-sub-actions" aria-hidden="true">
                <span>Tambah add-on</span>
                <span>Pasang kupon</span>
                <span>Jeda</span>
                <span className="is-danger">Batalkan</span>
              </div>
            </div>
          </Tile>

          <Tile
            index={1}
            className="lp-tile-cell is-span-1"
            title="Pendapatan"
            body="Pendapatan berulang per bulan, dengan laporan yang bisa diunduh."
          >
            <p className="lp-muted">Pendapatan bulan ini</p>
            <p className="lp-big lp-num">
              <CountUp to={18450000} prefix="Rp " duration={2} />
            </p>
            <div className="lp-bars" aria-hidden="true">
              {revenueBars.map((height, index) => (
                <motion.span
                  key={index}
                  style={{ height: `${height}%` }}
                  initial={{ scaleY: 0 }}
                  whileInView={{ scaleY: 1 }}
                  viewport={{ once: true }}
                  transition={{ duration: 0.6, ease, delay: 0.2 + index * 0.05 }}
                />
              ))}
            </div>
          </Tile>

          <Tile
            index={2}
            className="lp-tile-cell is-span-1"
            title="Tim dengan peran"
            body="Setiap anggota tim hanya melihat bagian yang menjadi tugasnya."
          >
            <StaggerList>
              {roles.map((item) => (
                <Fragment key={item.role}>
                  <span className="lp-role">{item.role}</span>
                  <span className="lp-muted">{item.sees}</span>
                </Fragment>
              ))}
            </StaggerList>
          </Tile>

          <Tile
            index={0}
            className="lp-tile-cell is-span-1"
            title="Email pelanggan"
            body="Tagihan, pengingat, dan pembayaran gagal tercatat lengkap."
          >
            <StaggerList>
              {[
                <>
                  <span>Invoice {example.invoice}</span>
                  <StatusStamp tone="paid">Terkirim</StatusStamp>
                </>,
                <>
                  <span>Pengingat jatuh tempo</span>
                  <StatusStamp tone="paid">Terkirim</StatusStamp>
                </>,
                <>
                  <span>Pembayaran gagal</span>
                  <StatusStamp tone="waiting">Antre</StatusStamp>
                </>,
              ]}
            </StaggerList>
          </Tile>

          <Tile
            index={1}
            className="lp-tile-cell is-span-1"
            title="Pembayaran"
            body="Transaksi dari Xendit dan Midtrans terkumpul di satu tabel."
          >
            <StaggerList>
              {[
                <>
                  <span>{example.customer}</span>
                  <StatusStamp tone="paid">Lunas</StatusStamp>
                </>,
                <>
                  <span>CV Maju Bersama</span>
                  <StatusStamp tone="waiting">Menunggu</StatusStamp>
                </>,
                <>
                  <span>Apotek Sehat Selalu</span>
                  <StatusStamp tone="void">Gagal</StatusStamp>
                </>,
              ]}
            </StaggerList>
          </Tile>


          <Tile
            index={2}
            className="lp-tile-cell is-span-2 is-security"
            title="Data setiap bisnis terpisah sepenuhnya"
            body="Pelanggan, invoice, dan pembayaran milik satu bisnis tidak pernah bisa dilihat oleh bisnis lain. Pemisahannya dijaga oleh sistem di setiap akses."
          >
            <SeparationVisual />
          </Tile>
        </div>
      </div>
    </section>
  )
}
