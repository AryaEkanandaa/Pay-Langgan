import type { ReactNode } from 'react'
import { motion } from 'motion/react'
import { BarChart3, CreditCard, Mail, Repeat, ShieldCheck, Users } from 'lucide-react'
import StatusStamp from '../ui/StatusStamp'
import { CountUp, ease, SpotlightCard, WordsReveal } from './motion'

function Tile({
  className,
  icon,
  title,
  body,
  index,
  children,
}: {
  className: string
  icon: ReactNode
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
        <span className="lp-tile-icon" aria-hidden="true">
          {icon}
        </span>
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

const team = [
  { initials: 'DM', name: 'Dimas', role: 'Admin', color: '#2747c9' },
  { initials: 'AY', name: 'Ayu', role: 'Sales', color: '#be185d' },
  { initials: 'FJ', name: 'Fajar', role: 'Finance', color: '#0f766e' },
]

export default function Features() {
  return (
    <section id="fitur" className="lp-features">
      <div className="lp-wrap">
        <div className="lp-section-head">
          <span className="lp-kicker">Fitur</span>
          <WordsReveal text="Semua yang Anda kelola, dari satu dashboard" className="lp-h2" />
        </div>

        <div className="lp-bento">
          <Tile
            index={0}
            className="lp-tile-cell is-wide"
            icon={<Repeat size={19} />}
            title="Detail langganan"
            body="Tambah add-on, pasang kupon, jeda, atau batalkan langganan dari satu halaman."
          >
            <div className="lp-sub-panel">
              <div className="lp-sub-head">
                <div>
                  <strong>Rina Pratiwi</strong>
                  <p className="lp-muted">Paket biji kopi bulanan, Rp 185.000 per bulan</p>
                </div>
                <StatusStamp tone="paid">Aktif</StatusStamp>
              </div>
              <dl className="lp-sub-rows">
                <div>
                  <dt>Tagihan berikutnya</dt>
                  <dd className="lp-num">15 Jan 2027, Rp 205.000</dd>
                </div>
                <div>
                  <dt>Add-on</dt>
                  <dd>Gilingan halus, 1</dd>
                </div>
                <div>
                  <dt>Kupon</dt>
                  <dd>PELANGGANBARU, hemat Rp 15.000</dd>
                </div>
                <div>
                  <dt>Debit otomatis</dt>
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
            className="lp-tile-cell is-narrow"
            icon={<BarChart3 size={19} />}
            title="Pendapatan"
            body="Pendapatan berulang per bulan, dengan laporan yang bisa diunduh sebagai PDF."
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
            className="lp-tile-cell is-third"
            icon={<Mail size={19} />}
            title="Email pelanggan"
            body="Tagihan, pengingat, dan pembayaran gagal tercatat lengkap."
          >
            <StaggerList>
              {[
                <>
                  <span>Invoice INV-202612-0142</span>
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
            index={3}
            className="lp-tile-cell is-third"
            icon={<CreditCard size={19} />}
            title="Pembayaran"
            body="Transaksi dari Xendit dan Midtrans terkumpul di satu tabel."
          >
            <StaggerList>
              {[
                <>
                  <span>Rina, Rp 185.000</span>
                  <StatusStamp tone="paid">Lunas</StatusStamp>
                </>,
                <>
                  <span>Budi, Rp 240.000</span>
                  <StatusStamp tone="waiting">Menunggu</StatusStamp>
                </>,
                <>
                  <span>Sari, Rp 185.000</span>
                  <StatusStamp tone="void">Gagal</StatusStamp>
                </>,
              ]}
            </StaggerList>
          </Tile>

          <Tile
            index={4}
            className="lp-tile-cell is-third"
            icon={<Users size={19} />}
            title="Tim dengan peran"
            body="Admin, Sales, dan Finance hanya melihat bagian yang menjadi tugasnya."
          >
            <motion.div className="lp-team" initial="rest" whileHover="fan" animate="rest">
              {team.map((member, index) => (
                <motion.span
                  key={member.name}
                  className="lp-avatar"
                  style={{ background: member.color, zIndex: team.length - index }}
                  variants={{
                    rest: { x: index * -12, rotate: 0 },
                    fan: { x: index * 6, rotate: (index - 1) * 6 },
                  }}
                  transition={{ type: 'spring', stiffness: 300, damping: 18 }}
                  title={member.name}
                >
                  {member.initials}
                </motion.span>
              ))}
            </motion.div>
            <div className="lp-team-roles">
              {team.map((member) => (
                <span key={member.role} className="lp-role">
                  {member.name}, {member.role}
                </span>
              ))}
            </div>
          </Tile>
        </div>

        <motion.div
          initial={{ opacity: 0, y: 24 }}
          whileInView={{ opacity: 1, y: 0 }}
          viewport={{ once: true, margin: '-60px' }}
          transition={{ duration: 0.7, ease }}
          className="lp-card lp-secure"
        >
          <span className="lp-scan" aria-hidden="true" />
          <span className="lp-secure-icon" aria-hidden="true">
            <ShieldCheck size={24} />
          </span>
          <p>
            <strong>Data setiap bisnis dipisah di tingkat database.</strong> Setiap permintaan hanya bisa membaca data
            milik bisnisnya sendiri, dijaga oleh Row Level Security PostgreSQL.
          </p>
        </motion.div>
      </div>
    </section>
  )
}
