import { Mail, CheckCircle2 } from 'lucide-react'

/** An older invoice peeking out behind the current one. Already paid. */
export function BackSheet({ number, month, className = '' }: { number: string; month: string; className?: string }) {
  return (
    <div className={`lp-back ${className}`} aria-hidden="true">
      <div className="lp-back-head">
        <span className="lp-back-biz">Kopi Senja</span>
        <span className="lp-back-num">{number}</span>
      </div>
      <p className="lp-back-line">
        <span>Paket biji kopi bulanan, {month}</span>
        <span className="lp-num">Rp 185.000</span>
      </p>
      <span className="lp-back-stamp">Lunas</span>
    </div>
  )
}

/** The billing email as it lands in the customer's inbox (story step 3). */
export function EmailCard({ show }: { show: boolean }) {
  return (
    <div className={`lp-companion lp-email ${show ? 'is-on' : ''}`} aria-hidden="true">
      <span className="lp-email-icon">
        <Mail size={16} />
      </span>
      <div className="lp-email-body">
        <p className="lp-email-from">Kopi Senja</p>
        <p className="lp-email-subject">Invoice Desember, Rp 185.000</p>
        <p className="lp-email-preview">Halo Rina, tagihan langganan Anda sudah terbit.</p>
        <span className="lp-email-cta">Bayar sekarang</span>
      </div>
    </div>
  )
}

/** Payment confirmation coming back from the gateway (story step 4). */
export function PaidToast({ show }: { show: boolean }) {
  return (
    <div className={`lp-companion lp-toast ${show ? 'is-on' : ''}`} aria-hidden="true">
      <CheckCircle2 size={18} />
      <div>
        <p className="lp-toast-title">Pembayaran diterima</p>
        <p className="lp-toast-sub">Xendit, Rp 185.000, INV-202612-0142</p>
      </div>
    </div>
  )
}

/** January's invoice, scheduled but not issued yet (story step 5). */
export function NextSheet({ show }: { show: boolean }) {
  return (
    <div className={`lp-companion lp-next ${show ? 'is-on' : ''}`} aria-hidden="true">
      <div className="lp-back-head">
        <span className="lp-back-biz">Kopi Senja</span>
        <span className="lp-back-num">Januari 2027</span>
      </div>
      <p className="lp-back-line">
        <span>Terbit 15 Jan, debit otomatis</span>
        <span className="lp-num">Rp 185.000</span>
      </p>
      <span className="lp-next-tag">Terjadwal</span>
    </div>
  )
}

const tickerItems: { number: string; name: string; amount: string; tone: 'paid' | 'waiting' | 'void' | 'info'; label: string }[] = [
  { number: 'INV-202612-0139', name: 'Bengkel Maju Jaya', amount: 'Rp 450.000', tone: 'paid', label: 'Lunas' },
  { number: 'INV-202612-0140', name: 'Studio Yoga Sanur', amount: 'Rp 320.000', tone: 'waiting', label: 'Menunggu bayar' },
  { number: 'INV-202612-0141', name: 'Laundry Bersih', amount: 'Rp 150.000', tone: 'paid', label: 'Lunas' },
  { number: 'INV-202612-0142', name: 'Rina Pratiwi', amount: 'Rp 185.000', tone: 'paid', label: 'Lunas' },
  { number: 'TRIAL', name: 'Toko Buku Aksara', amount: 'Rp 0', tone: 'info', label: 'Masa trial' },
  { number: 'INV-202612-0143', name: 'Klinik Gigi Senyum', amount: 'Rp 600.000', tone: 'void', label: 'Gagal' },
  { number: 'INV-202612-0144', name: 'Kos Melati', amount: 'Rp 1.200.000', tone: 'paid', label: 'Lunas' },
  { number: 'INV-202612-0145', name: 'Les Privat Cendekia', amount: 'Rp 275.000', tone: 'waiting', label: 'Menunggu bayar' },
]

const tickerItemsB: typeof tickerItems = [
  { number: 'INV-202612-0146', name: 'Gym Kuat Sehat', amount: 'Rp 350.000', tone: 'paid', label: 'Lunas' },
  { number: 'INV-202612-0147', name: 'Katering Bu Sri', amount: 'Rp 900.000', tone: 'waiting', label: 'Menunggu bayar' },
  { number: 'TRIAL', name: 'Kursus Bahasa Lingua', amount: 'Rp 0', tone: 'info', label: 'Masa trial' },
  { number: 'INV-202612-0148', name: 'Coworking Ruang Temu', amount: 'Rp 750.000', tone: 'paid', label: 'Lunas' },
  { number: 'INV-202612-0149', name: 'Salon Ayu', amount: 'Rp 210.000', tone: 'paid', label: 'Lunas' },
  { number: 'INV-202612-0150', name: 'Toko Tani Subur', amount: 'Rp 480.000', tone: 'void', label: 'Gagal' },
  { number: 'INV-202612-0151', name: 'Penitipan Anak Pelangi', amount: 'Rp 1.500.000', tone: 'paid', label: 'Lunas' },
  { number: 'INV-202612-0152', name: 'Bimbel Juara', amount: 'Rp 400.000', tone: 'waiting', label: 'Menunggu bayar' },
]

function TickerRow({ items, reverse = false }: { items: typeof tickerItems; reverse?: boolean }) {
  const row = [...items, ...items]
  return (
      <div className={`lp-ticker-track ${reverse ? 'is-reverse' : ''}`}>
        {row.map((item, index) => (
          <div key={index} className="lp-receipt">
            <p className="lp-receipt-num">{item.number}</p>
            <p className="lp-receipt-name">{item.name}</p>
            <div className="lp-receipt-foot">
              <span className="lp-num">{item.amount}</span>
              <span className={`lp-chip is-${item.tone}`}>{item.label}</span>
            </div>
          </div>
        ))}
      </div>
  )
}

/** Two rows of receipts moving in opposite directions, like a busy billing
 *  desk. Both pause on hover. */
export function ReceiptTicker() {
  return (
    <div className="lp-ticker" aria-hidden="true">
      <TickerRow items={tickerItems} />
      <TickerRow items={tickerItemsB} reverse />
    </div>
  )
}
