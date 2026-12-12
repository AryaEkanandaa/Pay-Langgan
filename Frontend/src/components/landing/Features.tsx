import { useCallback, useState, type ReactNode } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import { CreditCard, Lock, Mail, Maximize2, ShieldCheck } from 'lucide-react'
import StatusStamp from '../ui/StatusStamp'
import { example } from './data'
import { ease, Reveal } from './motion'
import FeatureDialog, { type FeatureDetail } from './FeatureDialog'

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

interface Feature {
  id: string
  /** Grid placement: '' (one column), 'is-wide' (two) or 'is-full' (all three). */
  span: '' | 'is-wide' | 'is-full'
  tint: '' | 'is-amber' | 'is-slate'
  lead: string
  rest: string
  art: ReactNode
  detail: FeatureDetail
}

const features: Feature[] = [
  {
    id: 'invoice',
    span: 'is-wide',
    tint: '',
    lead: 'Invoice terbit otomatis.',
    rest: 'Bernomor, lengkap dengan add-on dan kupon, lalu terkirim ke email pelanggan setiap periode.',
    art: (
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
    ),
    detail: {
      title: 'Invoice terbit dan terkirim tanpa Anda buat satu per satu',
      body: 'Saat trial berakhir dan di setiap periode berikutnya, PayLanggan membuat invoice dari langganan pelanggan, memberinya nomor, lalu mengirimkannya ke email pelanggan bersama tautan pembayaran. Anda cukup memantau statusnya.',
      extra: (
        <div className="lp-screen is-card">
          <p className="lp-mail-head">
            <Mail size={15} /> Invoice Desember dari {example.seller}
          </p>
          <p>
            Halo {example.customer}, tagihan langganan {example.plan} sudah terbit sebesar{' '}
            <strong className="lp-num">{example.totalLabel}</strong>, jatuh tempo 17 Des 2026.
          </p>
          <div className="lp-pay-btn" style={{ marginTop: 14, marginBottom: 0 }}>
            Bayar sekarang
          </div>
        </div>
      ),
      points: [
        { title: 'Total dihitung otomatis', body: 'Harga paket, add-on, dan potongan kupon dijumlahkan sendiri di setiap invoice.' },
        { title: 'Email di setiap kejadian penting', body: 'Pelanggan menerima email saat invoice terbit, saat lunas, dan saat pembayaran gagal.' },
        { title: 'Status lunas tanpa dicocokkan', body: 'Begitu pembayaran dari Xendit atau Midtrans masuk, invoice langsung berubah menjadi lunas.' },
        { title: 'Tampil dengan merek Anda', body: 'Logo, warna, dan catatan di invoice bisa disesuaikan dari pengaturan.' },
      ],
    },
  },
  {
    id: 'pendapatan',
    span: '',
    tint: 'is-slate',
    lead: 'Pendapatan bulanan.',
    rest: 'Laporan berulang yang bisa diunduh.',
    art: (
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
    ),
    detail: {
      title: 'Lihat pendapatan berulang tanpa menghitung manual',
      body: 'Halaman ringkasan di dashboard menghitung pendapatan dari pembayaran yang benar-benar tercatat, lalu menampilkannya bersama jumlah pelanggan aktif dan invoice yang belum dibayar. Laporannya bisa diunduh kapan saja.',
      extra: (
        <div className="lp-kpis">
          {[
            ['Pelanggan aktif', '128'],
            ['Invoice belum dibayar', '9'],
            ['Pembayaran gagal', '2'],
          ].map(([label, value]) => (
            <div key={label} className="lp-screen is-card lp-kpi">
              <span className="lp-muted">{label}</span>
              <strong className="lp-big lp-num">{value}</strong>
            </div>
          ))}
        </div>
      ),
      points: [
        { title: 'Grafik per bulan', body: 'Naik turunnya pendapatan berulang terlihat dari bulan ke bulan.' },
        { title: 'Satu halaman ringkasan', body: 'Pendapatan, pelanggan aktif, dan invoice tertunda tampil bersama.' },
        { title: 'Masalah terlihat cepat', body: 'Pembayaran yang gagal langsung kelihatan, jadi bisa segera ditindaklanjuti.' },
        { title: 'Laporan PDF', body: 'Ekspor laporan pendapatan untuk pembukuan atau dibagikan ke tim.' },
      ],
    },
  },
  {
    id: 'checkout',
    span: '',
    tint: 'is-amber',
    lead: 'Checkout di website Anda.',
    rest: 'Pasang tombol bayar, pelanggan berlangganan dengan kartu kredit.',
    art: (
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
    ),
    detail: {
      title: 'Terima langganan langsung dari website Anda',
      body: 'Salin satu skrip ke website, lalu pasang tombol checkout atau tabel harga. Pelanggan memilih paket dan membayar dengan kartu kredit tanpa meninggalkan halaman Anda.',
      extra: (
        <pre className="lp-screen is-card lp-code">
          <code>
            {`<script
  src=".../paylanggan.js"
  data-pl-site="..."></script>

<button
  data-pl-checkout
  data-pl-plan="...">
  Langganan sekarang
</button>`}
          </code>
        </pre>
      ),
      points: [
        { title: 'Tombol checkout atau tabel harga, tinggal salin', body: 'Kode dibuat di halaman Integrasi Website, termasuk versi untuk React dan WordPress.' },
        { title: 'Warna dan gaya tombol bisa disesuaikan', body: 'Pilih gaya dan warna, lalu lihat pratinjaunya sebelum disalin.' },
        { title: 'Pembayaran kartu kredit lewat Xendit atau Midtrans', body: 'Pelanggan membayar di jendela checkout, dan langganannya langsung tercatat.' },
        { title: 'Status pemasangan terdeteksi dari dashboard', body: 'Dashboard menunjukkan kapan skrip terakhir terlihat dan berapa tombol yang terpasang.' },
      ],
    },
  },
  {
    id: 'portal',
    span: '',
    tint: '',
    lead: 'Portal pelanggan.',
    rest: 'Pelanggan masuk lewat tautan email, melihat tagihan, dan melanjutkan pembayaran.',
    art: (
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
    ),
    detail: {
      title: 'Pelanggan mengurus tagihannya sendiri',
      body: 'Pelanggan masuk ke portal tanpa password, cukup lewat tautan yang dikirim ke email mereka. Di sana mereka melihat langganan, membuka invoice, dan membayar tagihan yang tertunda, sehingga pertanyaan soal tagihan ke tim Anda berkurang.',
      extra: (
        <div className="lp-screen is-card">
          <p className="lp-mail-head">
            <Mail size={15} /> Tautan masuk portal {example.seller}
          </p>
          <p>Klik tombol di bawah untuk masuk ke portal pelanggan. Tautan ini hanya berlaku untuk email Anda.</p>
          <div className="lp-pay-btn" style={{ marginTop: 14, marginBottom: 0 }}>
            Masuk ke portal
          </div>
        </div>
      ),
      points: [
        { title: 'Masuk tanpa password', body: 'Pelanggan cukup memasukkan email, lalu membuka tautan masuk yang dikirim.' },
        { title: 'Langganan dan invoice di satu tempat', body: 'Semua langganan aktif dan riwayat invoice terlihat beserta statusnya.' },
        { title: 'Bayar tagihan yang tertunda', body: 'Invoice yang belum dibayar bisa dilanjutkan pembayarannya langsung dari portal.' },
        { title: 'Pasang di website Anda', body: 'Tombol menuju portal bisa ditaruh di halaman akun atau bantuan website Anda.' },
      ],
    },
  },
  {
    id: 'peran',
    span: '',
    tint: 'is-slate',
    lead: 'Tim dengan peran.',
    rest: 'Setiap anggota hanya melihat bagian yang menjadi tugasnya.',
    art: (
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
    ),
    detail: {
      title: 'Bagi pekerjaan tanpa membuka semua data',
      body: 'Tambahkan anggota tim dan beri setiap orang satu peran. Peran menentukan halaman yang terlihat dan tindakan yang boleh dilakukan, dan setiap perubahan penting tercatat dengan nama pelakunya.',
      extra: (
        <div className="lp-screen is-card">
          <p className="lp-screen-title">Log aktivitas</p>
          <div className="lp-rows">
            {[
              ['Rina (Admin)', 'mengubah peran Budi menjadi Sales'],
              ['Budi (Sales)', 'menambahkan pelanggan CV Maju Bersama'],
              ['Sari (Finance)', 'menandai invoice INV-202612-0141 lunas'],
            ].map(([who, what]) => (
              <div key={who} className="lp-row">
                <span className="lp-row-main">
                  <strong>{who}</strong>
                  <span className="lp-muted">{what}</span>
                </span>
              </div>
            ))}
          </div>
        </div>
      ),
      points: [
        { title: 'Admin', body: 'Mengelola semua bagian, pengaturan bisnis, dan anggota tim.' },
        { title: 'Sales', body: 'Mengurus pelanggan dan langganan sehari-hari.' },
        { title: 'Finance', body: 'Mengurus invoice, pembayaran, dan laporan.' },
        { title: 'Log aktivitas', body: 'Setiap perubahan penting tercatat beserta siapa yang melakukannya.' },
      ],
    },
  },
  {
    id: 'data',
    span: 'is-full',
    tint: 'is-slate',
    lead: 'Data setiap bisnis terpisah sepenuhnya.',
    rest: 'Pelanggan, invoice, dan pembayaran milik satu bisnis tidak pernah bisa dilihat bisnis lain. Pemisahannya dijaga sistem di setiap akses.',
    art: (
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
    ),
    detail: {
      title: 'Data Anda hanya bisa dibuka oleh bisnis Anda',
      body: 'Setiap bisnis di PayLanggan punya ruang datanya sendiri. Pemisahan ini dijaga langsung di database, bukan hanya di tampilan, sehingga tetap berlaku di setiap akses, termasuk dari halaman checkout dan portal pelanggan.',
      extra: (
        <div className="lp-screen is-card">
          <p className="lp-screen-title">Setiap permintaan data</p>
          <div className="lp-rows">
            {[
              ['Bisnis dikenali dari akun atau tautan', 'paid', 'Cocok'],
              ['Hanya baris milik bisnis itu yang terbaca', 'paid', 'Dibatasi'],
              ['Permintaan ke data bisnis lain', 'void', 'Ditolak'],
            ].map(([label, tone, stamp]) => (
              <div key={label} className="lp-row">
                <span className="lp-row-main">
                  <span>{label}</span>
                </span>
                <StatusStamp tone={tone as 'paid' | 'void'}>{stamp}</StatusStamp>
              </div>
            ))}
          </div>
        </div>
      ),
      points: [
        { title: 'Terpisah per bisnis', body: 'Pelanggan, invoice, dan pembayaran disimpan terpisah untuk setiap bisnis.' },
        { title: 'Dijaga di database', body: 'Pembatasan berlaku di tingkat database, bukan hanya disembunyikan di layar.' },
        { title: 'Akses sesuai peran', body: 'Di dalam satu bisnis pun, anggota tim hanya membuka bagian sesuai perannya.' },
        { title: 'Bisa ditelusuri', body: 'Riwayat aktivitas mencatat perubahan penting untuk diperiksa kapan saja.' },
      ],
    },
  },
]

/** A bento tile: a two-tone sentence on top, a product screen on a tinted floor
 *  below, and a corner button that opens the feature in a larger panel. */
function Tile({ feature, index, onOpen }: { feature: Feature; index: number; onOpen: () => void }) {
  return (
    <motion.div
      className={feature.span}
      initial={{ opacity: 0, y: 24 }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, margin: '-60px' }}
      transition={{ duration: 0.6, ease, delay: (index % 3) * 0.08 }}
    >
      <motion.article
        layoutId={`lp-feature-${feature.id}`}
        className={`lp-tile is-openable ${feature.span === 'is-full' ? 'is-split' : ''}`}
        onClick={onOpen}
        style={{ borderRadius: 12 }}
        transition={{ duration: 0.4, ease }}
      >
        <h3 className="lp-tile-text">
          {feature.lead} <span className="lp-tone">{feature.rest}</span>
        </h3>
        <div className={`lp-tile-art ${feature.tint}`} aria-hidden="true">
          {feature.art}
        </div>
        <button
          type="button"
          className="lp-tile-open"
          onClick={onOpen}
          aria-haspopup="dialog"
          aria-label={`Lihat detail: ${feature.lead.replace(/\.$/, '')}`}
        >
          <Maximize2 size={15} aria-hidden="true" />
        </button>
      </motion.article>
    </motion.div>
  )
}

export default function Features() {
  const [openId, setOpenId] = useState<string | null>(null)
  const close = useCallback(() => setOpenId(null), [])
  const open = features.find((feature) => feature.id === openId)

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
          {features.map((feature, index) => (
            <Tile key={feature.id} feature={feature} index={index} onOpen={() => setOpenId(feature.id)} />
          ))}
        </div>
      </div>

      <AnimatePresence>
        {open && (
          <FeatureDialog
            key={open.id}
            layoutId={`lp-feature-${open.id}`}
            detail={open.detail}
            tint={open.tint}
            art={open.art}
            onClose={close}
          />
        )}
      </AnimatePresence>
    </section>
  )
}
