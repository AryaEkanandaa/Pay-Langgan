import { Mail, CreditCard, RefreshCw } from 'lucide-react'

/**
 * The example invoice that carries the landing page story. `step` follows the
 * life of one subscription:
 *   1 trial started, 2 invoice issued, 3 email sent, 4 paid, 5 renewed.
 * Rows appear as the step advances; the stamp is re-mounted whenever its label
 * changes so the "drop" animation plays once per change.
 */
export type InvoiceStep = 1 | 2 | 3 | 4 | 5

interface InvoiceSheetProps {
  step: InvoiceStep
  /** Render without entrance animation (static copies on small screens). */
  still?: boolean
  className?: string
}

const stampFor = (step: InvoiceStep) => {
  if (step === 1) return { label: 'Masa trial', tone: 'info' }
  if (step <= 3) return { label: 'Menunggu bayar', tone: 'waiting' }
  return { label: 'Lunas', tone: 'paid' }
}

export default function InvoiceSheet({ step, still = false, className = '' }: InvoiceSheetProps) {
  const issued = step >= 2
  const stamp = stampFor(step)

  return (
    <div className={`lp-sheet ${still ? 'is-still' : ''} ${className}`} aria-label="Contoh invoice langganan">
      <div className="lp-sheet-head">
        <div>
          <p className="lp-sheet-biz">Kopi Senja</p>
          <p className="lp-sheet-sub">Tagihan untuk Rina Pratiwi</p>
        </div>
        <div className="lp-sheet-num">
          <p className="lp-sheet-label">{issued ? 'Invoice' : 'Langganan'}</p>
          <p className="lp-sheet-strong">{issued ? 'INV-202612-0142' : 'Mulai 1 Des 2026'}</p>
        </div>
      </div>

      <div className="lp-sheet-lines">
        <div className="lp-sheet-line">
          <span>{issued ? 'Paket biji kopi bulanan, Desember' : 'Paket biji kopi bulanan, trial 14 hari'}</span>
          <span className="lp-num">{issued ? 'Rp 185.000' : 'Rp 0'}</span>
        </div>
        <div className="lp-sheet-line is-total">
          <span>{issued ? 'Jatuh tempo 17 Des 2026' : 'Trial berakhir 15 Des 2026'}</span>
          <span className="lp-num lp-sheet-total">{issued ? 'Rp 185.000' : 'Rp 0'}</span>
        </div>
      </div>

      <div className="lp-sheet-events">
        <div className={`lp-reveal ${step >= 3 ? 'is-on' : ''}`}>
          <div>
            <p className="lp-event">
              <Mail aria-hidden="true" size={15} />
              <span>Email terkirim ke rina@kopisenja.id</span>
            </p>
          </div>
        </div>
        <div className={`lp-reveal ${step >= 4 ? 'is-on' : ''}`}>
          <div>
            <p className="lp-event">
              <CreditCard aria-hidden="true" size={15} />
              <span>Dibayar lewat Xendit, 15 Des pukul 10.12</span>
            </p>
          </div>
        </div>
        <div className={`lp-reveal ${step >= 5 ? 'is-on' : ''}`}>
          <div>
            <p className="lp-event is-next">
              <RefreshCw aria-hidden="true" size={15} />
              <span>Tagihan berikutnya 15 Jan 2027, debit otomatis</span>
            </p>
          </div>
        </div>
      </div>

      <div className="lp-sheet-foot">
        <span className="lp-sheet-label">Status</span>
        <span key={stamp.label} className={`lp-stamp is-${stamp.tone}`}>
          {stamp.label}
        </span>
      </div>
    </div>
  )
}
