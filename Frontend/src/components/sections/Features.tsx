import type { ReactNode } from 'react'

function Tile({ className = '', lead, rest, children }: { className?: string; lead: string; rest: string; children: ReactNode }) {
  return (
    <article className={`lp-tile ${className}`}>
      <p className="lp-tile-caption">
        <strong>{lead}</strong> {rest}
      </p>
      <div className="lp-tile-ui">{children}</div>
    </article>
  )
}

function SmallStamp({ tone, children }: { tone: 'paid' | 'waiting' | 'void' | 'info'; children: ReactNode }) {
  return <span className={`lp-chip is-${tone}`}>{children}</span>
}

const revenueBars = [42, 48, 51, 55, 61, 64, 70, 74, 79, 86, 92, 100]

export default function Features() {
  return (
    <section id="fitur" className="lp-section lp-screen">
      <div className="lp-wrap">
        <h2 className="lp-h2">Yang Anda kelola dari dashboard</h2>

        <div className="lp-bento">
          <Tile
            className="is-subscription"
            lead="Detail langganan."
            rest="Tambah add-on, pasang kupon, jeda, atau batalkan dari satu tempat."
          >
            <div className="lp-mini">
              <div className="lp-mini-head">
                <div>
                  <p className="lp-mini-title">Rina Pratiwi</p>
                  <p className="lp-mini-sub">Paket biji kopi bulanan, Rp 185.000 per bulan</p>
                </div>
                <span className="lp-stamp is-paid is-static">Aktif</span>
              </div>
              <dl className="lp-mini-rows">
                <div>
                  <dt>Tagihan berikutnya</dt>
                  <dd>15 Jan 2027, Rp 205.000</dd>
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
              <div className="lp-mini-actions" aria-hidden="true">
                <span>Tambah add-on</span>
                <span>Pasang kupon</span>
                <span>Jeda</span>
                <span className="is-danger">Batalkan</span>
              </div>
            </div>
          </Tile>

          <Tile className="is-email" lead="Email pelanggan." rest="Tagihan, pengingat, dan pembayaran gagal tercatat lengkap.">
            <ul className="lp-mini-list">
              <li>
                <span>Invoice INV-202612-0142</span>
                <SmallStamp tone="paid">Terkirim</SmallStamp>
              </li>
              <li>
                <span>Pengingat jatuh tempo</span>
                <SmallStamp tone="paid">Terkirim</SmallStamp>
              </li>
              <li>
                <span>Pembayaran gagal</span>
                <SmallStamp tone="waiting">Antre</SmallStamp>
              </li>
            </ul>
          </Tile>

          <Tile className="is-payments" lead="Pembayaran." rest="Semua transaksi dari Xendit dan Midtrans di satu tabel.">
            <ul className="lp-mini-list">
              <li>
                <span>Rina Pratiwi</span>
                <span className="lp-num">Rp 185.000</span>
                <SmallStamp tone="paid">Lunas</SmallStamp>
              </li>
              <li>
                <span>Budi Santoso</span>
                <span className="lp-num">Rp 240.000</span>
                <SmallStamp tone="waiting">Menunggu</SmallStamp>
              </li>
              <li>
                <span>Sari Wulandari</span>
                <span className="lp-num">Rp 185.000</span>
                <SmallStamp tone="void">Gagal</SmallStamp>
              </li>
            </ul>
          </Tile>

          <Tile className="is-revenue" lead="Pendapatan." rest="Pendapatan berulang per bulan, dan laporannya bisa diunduh sebagai PDF.">
            <div className="lp-mini-revenue">
              <p className="lp-mini-sub">Pendapatan bulan ini</p>
              <p className="lp-mini-big lp-num">Rp 18.450.000</p>
              <div className="lp-bars" aria-hidden="true">
                {revenueBars.map((height, index) => (
                  <span key={index} style={{ height: `${height}%` }} />
                ))}
              </div>
            </div>
          </Tile>

          <Tile className="is-team" lead="Tim dengan peran." rest="Admin, Sales, dan Finance hanya melihat bagian yang menjadi tugasnya.">
            <ul className="lp-mini-list">
              <li>
                <span>Dimas</span>
                <span className="lp-role">Admin</span>
              </li>
              <li>
                <span>Ayu</span>
                <span className="lp-role">Sales</span>
              </li>
              <li>
                <span>Fajar</span>
                <span className="lp-role">Finance</span>
              </li>
            </ul>
          </Tile>
        </div>
      </div>
    </section>
  )
}
