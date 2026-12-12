import { motion } from 'motion/react'
import StatusStamp, { type StampTone } from '../ui/StatusStamp'
import { example } from './data'
import { ease } from './motion'

/** The four dashboard pages shown on the landing page. All rows are invented. */
export type DashboardView = 'ringkasan' | 'pelanggan' | 'langganan' | 'invoice'

export const dashboardViews: Array<{ id: DashboardView; label: string; caption: string }> = [
  { id: 'ringkasan', label: 'Ringkasan', caption: 'Pendapatan dan tagihan bulan ini dalam satu layar.' },
  { id: 'pelanggan', label: 'Pelanggan', caption: 'Semua pelanggan beserta langganan dan kontaknya.' },
  { id: 'langganan', label: 'Langganan', caption: 'Paket, tagihan berikutnya, dan status tiap langganan.' },
  { id: 'invoice', label: 'Invoice', caption: 'Setiap invoice yang terbit, dari menunggu sampai lunas.' },
]

const kpis = [
  { label: 'Pendapatan bulan ini', value: 'Rp 18.450.000' },
  { label: 'Pelanggan aktif', value: '128' },
  { label: 'Invoice belum dibayar', value: '9' },
]

const bars = [42, 48, 46, 55, 61, 58, 66, 72, 70, 79, 86, 94]

type Row = { main: string; sub: string; end: string; tone: StampTone; stamp: string }

const rows: Record<Exclude<DashboardView, 'ringkasan'>, Row[]> = {
  pelanggan: [
    { main: example.customer, sub: example.email, end: '2 langganan', tone: 'paid', stamp: 'Aktif' },
    { main: 'CV Maju Bersama', sub: 'keuangan@majubersama.co.id', end: '1 langganan', tone: 'paid', stamp: 'Aktif' },
    { main: 'Apotek Sehat Selalu', sub: 'admin@apoteksehat.id', end: '1 langganan', tone: 'info', stamp: 'Masa trial' },
    { main: 'Klinik Pratama Medika', sub: 'billing@pratamamedika.id', end: '0 langganan', tone: 'muted', stamp: 'Diarsipkan' },
  ],
  langganan: [
    { main: example.customer, sub: example.plan, end: 'Tagihan 15 Jan', tone: 'paid', stamp: 'Aktif' },
    { main: 'CV Maju Bersama', sub: 'Kasirku Bisnis bulanan', end: 'Tagihan 20 Jan', tone: 'paid', stamp: 'Aktif' },
    { main: 'Apotek Sehat Selalu', sub: 'Kasirku Pro bulanan', end: 'Trial sampai 28 Des', tone: 'info', stamp: 'Masa trial' },
    { main: 'Warung Berkah', sub: 'Kasirku Starter bulanan', end: 'Berhenti 1 Des', tone: 'void', stamp: 'Dibatalkan' },
  ],
  invoice: [
    { main: example.invoice, sub: example.customer, end: example.totalLabel, tone: 'paid', stamp: 'Lunas' },
    { main: 'INV-202612-0141', sub: 'CV Maju Bersama', end: 'Rp 899.000', tone: 'waiting', stamp: 'Menunggu bayar' },
    { main: 'INV-202612-0140', sub: 'Apotek Sehat Selalu', end: 'Rp 349.000', tone: 'void', stamp: 'Gagal' },
    { main: 'INV-202612-0139', sub: 'Warung Berkah', end: 'Rp 249.000', tone: 'paid', stamp: 'Lunas' },
  ],
}

function Overview({ compact }: { compact: boolean }) {
  return (
    <div className="lp-dash-overview">
      <div className="lp-dash-kpis">
        {(compact ? kpis.slice(0, 2) : kpis).map((kpi) => (
          <div key={kpi.label} className="lp-dash-kpi">
            <span className="lp-muted">{kpi.label}</span>
            <strong className="lp-num">{kpi.value}</strong>
          </div>
        ))}
      </div>
      <div className="lp-dash-chart">
        <span className="lp-muted">Pendapatan 12 bulan terakhir</span>
        <div className="lp-bars">
          {bars.map((height, index) => (
            <motion.span
              key={index}
              style={{ height: `${height}%` }}
              initial={{ scaleY: 0 }}
              animate={{ scaleY: 1 }}
              transition={{ duration: 0.5, ease, delay: 0.5 + index * 0.04 }}
            />
          ))}
        </div>
      </div>
    </div>
  )
}

function Table({ items }: { items: Row[] }) {
  return (
    <div className="lp-rows lp-dash-table">
      {items.map((item) => (
        <div key={item.main} className="lp-row">
          <span className="lp-row-main">
            <strong className="lp-num">{item.main}</strong>
            <span className="lp-muted">{item.sub}</span>
          </span>
          <span className="lp-dash-end lp-num">{item.end}</span>
          <StatusStamp tone={item.tone}>{item.stamp}</StatusStamp>
        </div>
      ))}
    </div>
  )
}

/**
 * A drawing of the PayLanggan dashboard: window bar, page list on the left and
 * the chosen page on the right. `compact` drops the side list for the hero.
 */
export default function DashboardWindow({ view, compact = false }: { view: DashboardView; compact?: boolean }) {
  const current = dashboardViews.find((item) => item.id === view)!

  return (
    <div className={`lp-dash ${compact ? 'is-compact' : ''}`}>
      <div className="lp-dash-bar">
        <span className="lp-dash-dots" aria-hidden="true">
          <i />
          <i />
          <i />
        </span>
        <span className="lp-muted">Dashboard {example.seller}</span>
      </div>
      <div className="lp-dash-body">
        {!compact && (
          <ul className="lp-dash-side">
            {dashboardViews.map((item) => (
              <li key={item.id} className={item.id === view ? 'is-active' : ''}>
                {item.label}
              </li>
            ))}
          </ul>
        )}
        <div className="lp-dash-main">
          <p className="lp-dash-title">{current.label}</p>
          {view === 'ringkasan' ? <Overview compact={compact} /> : <Table items={rows[view]} />}
        </div>
      </div>
    </div>
  )
}
