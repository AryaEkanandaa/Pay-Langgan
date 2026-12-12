import { motion } from 'motion/react'
import StatusStamp from '../ui/StatusStamp'
import { ease, Reveal } from './motion'

const steps = [
  {
    title: 'Atur paket sekali',
    body: 'Masukkan produk, paket, harga, add-on, dan kupon di katalog. Pilih masa trial dan periode tagihan.',
    stamps: [{ tone: 'info', label: 'Katalog siap' }],
  },
  {
    title: 'Pelanggan mulai berlangganan',
    body: 'Lewat tombol checkout di website Anda atau didaftarkan tim dari dashboard. Kartu kredit tersimpan untuk bayar otomatis.',
    stamps: [{ tone: 'info', label: 'Masa trial' }],
  },
  {
    title: 'Tagihan berjalan sendiri',
    body: 'Setiap periode invoice terbit, email terkirim, dan pembayaran dari Xendit atau Midtrans langsung mengubah status invoice.',
    stamps: [
      { tone: 'waiting', label: 'Menunggu bayar' },
      { tone: 'paid', label: 'Lunas' },
    ],
  },
] as const

export default function HowItWorks() {
  return (
    <section id="cara-kerja" className="lp-section">
      <div className="lp-wrap">
        <Reveal className="lp-section-head">
          <h2 className="lp-h2">
            Dari paket sampai lunas dalam tiga langkah.{' '}
            <span className="lp-tone">Setelah diatur, setiap periode berikutnya berjalan tanpa campur tangan.</span>
          </h2>
        </Reveal>

        <ol className="lp-steps">
          {steps.map((step, index) => (
            <motion.li
              key={step.title}
              className="lp-step"
              initial={{ opacity: 0, y: 20 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={{ once: true, margin: '-60px' }}
              transition={{ duration: 0.6, ease, delay: index * 0.08 }}
            >
              <div className="lp-step-head">
                <span className="lp-step-num">{index + 1}</span>
                <span className="lp-step-line" aria-hidden="true" />
              </div>
              <h3 className="lp-h3">{step.title}</h3>
              <p className="lp-body">{step.body}</p>
              <div className="lp-step-stamps">
                {step.stamps.map((stamp) => (
                  <StatusStamp key={stamp.label} tone={stamp.tone}>
                    {stamp.label}
                  </StatusStamp>
                ))}
              </div>
            </motion.li>
          ))}
        </ol>
      </div>
    </section>
  )
}
