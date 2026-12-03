import { useEffect, useRef, useState } from 'react'
import InvoiceSheet, { type InvoiceStep } from './InvoiceSheet'
import { EmailCard, NextSheet, PaidToast } from './PaperBits'

const steps: { step: InvoiceStep; title: string; body: string }[] = [
  {
    step: 1,
    title: 'Pelanggan mulai trial',
    body: 'Rina memilih paket biji kopi bulanan dengan trial 14 hari. Langganannya langsung tercatat, dan belum ada tagihan.',
  },
  {
    step: 2,
    title: 'Invoice terbit sendiri',
    body: 'Saat trial berakhir, invoice dibuat otomatis lengkap dengan nomor, rincian paket, dan tanggal jatuh tempo.',
  },
  {
    step: 3,
    title: 'Email tagihan terkirim',
    body: 'Rina menerima email berisi invoice dan tautan pembayaran. Setiap pengiriman tercatat di halaman Email Pelanggan.',
  },
  {
    step: 4,
    title: 'Dibayar lewat Xendit atau Midtrans',
    body: 'Begitu gateway mengonfirmasi pembayaran, invoice berubah menjadi lunas. Tidak ada yang perlu dicocokkan manual.',
  },
  {
    step: 5,
    title: 'Bulan depan berulang',
    body: 'Langganan diperpanjang dan tagihan berikutnya sudah terjadwal. Dengan debit otomatis, kartu pelanggan ditagih tanpa perlu membuka email.',
  },
]

export default function HowItWorks() {
  const [active, setActive] = useState<InvoiceStep>(1)
  const stepRefs = useRef<(HTMLElement | null)[]>([])

  useEffect(() => {
    const nodes = stepRefs.current.filter((node): node is HTMLElement => node !== null)
    if (nodes.length === 0 || typeof IntersectionObserver === 'undefined') return

    // A step is active while it crosses the middle band of the viewport.
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            const value = Number((entry.target as HTMLElement).dataset.step)
            setActive(value as InvoiceStep)
          }
        }
      },
      { rootMargin: '-45% 0px -45% 0px' },
    )
    nodes.forEach((node) => observer.observe(node))
    return () => observer.disconnect()
  }, [])

  return (
    <section id="cara-kerja" className="lp-story">
      <div className="lp-story-head">
        <div className="lp-wrap">
          <h2 className="lp-h2 lp-story-title">Satu langganan, dari trial sampai lunas</h2>
        </div>
      </div>
      <div className="lp-wrap lp-story-grid">
        <ol className="lp-story-steps">
          {steps.map((item, index) => (
            <li
              key={item.step}
              ref={(node) => {
                stepRefs.current[index] = node
              }}
              data-step={item.step}
              className={`lp-step ${active === item.step ? 'is-active' : ''}`}
            >
              <div className="lp-step-text">
                <span className="lp-step-n" aria-hidden="true">
                  {item.step}
                </span>
                <h3 className="lp-h3">{item.title}</h3>
                <p className="lp-body">{item.body}</p>
              </div>
              <div className="lp-step-sheet">
                <InvoiceSheet step={item.step} still />
              </div>
            </li>
          ))}
        </ol>

        <div className="lp-story-stage" aria-hidden="true">
          <div className="lp-story-sticky">
            <div className="lp-stage">
              <NextSheet show={active >= 5} />
              <InvoiceSheet step={active} />
              <EmailCard show={active === 3} />
              <PaidToast show={active === 4} />
            </div>
            <div className="lp-story-progress">
              {steps.map((item) => (
                <span key={item.step} className={item.step <= active ? 'is-done' : ''} />
              ))}
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
