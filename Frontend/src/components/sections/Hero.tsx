import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import InvoiceSheet, { type InvoiceStep } from './InvoiceSheet'
import { BackSheet } from './PaperBits'

export default function Hero() {
  // The invoice opens as "waiting" and is paid once, a moment after load.
  const [step, setStep] = useState<InvoiceStep>(3)

  useEffect(() => {
    const timer = window.setTimeout(() => setStep(4), 1400)
    return () => window.clearTimeout(timer)
  }, [])

  return (
    <section className="lp-hero lp-screen">
      <div className="lp-wrap lp-hero-grid">
        <div className="lp-hero-copy">
          <h1 className="lp-h1">
            Tagihan langganan terbit, terkirim, dan lunas tanpa dikejar manual.
          </h1>
          <p className="lp-hero-lead">
            Atur produk dan paket sekali. Setiap periode, invoice dibuat, dikirim
            ke email pelanggan, dan dibayar lewat Xendit atau Midtrans. Anda tinggal
            melihat siapa yang sudah lunas.
          </p>
          <div className="lp-hero-actions">
            <Link to="/register" className="lp-btn is-brand">
              Daftarkan bisnis
            </Link>
            <a href="#cara-kerja" className="lp-link-light">
              Lihat cara kerjanya
            </a>
          </div>
        </div>

        <div className="lp-hero-sheet">
          <div className="lp-stack">
            <BackSheet number="INV-202610-0118" month="Oktober" className="is-oct" />
            <BackSheet number="INV-202611-0130" month="November" className="is-nov" />
            <InvoiceSheet step={step} />
          </div>
        </div>
      </div>
    </section>
  )
}
