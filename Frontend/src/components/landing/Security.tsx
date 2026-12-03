import { motion } from 'motion/react'
import { Check, Lock, ShieldCheck } from 'lucide-react'
import { ease, Reveal, WordsReveal } from './motion'

const points = [
  'Tim Anda hanya melihat data bisnis Anda sendiri.',
  'Angka uang hanya terlihat oleh Admin dan Finance.',
  'Setiap perubahan penting tercatat di riwayat aktivitas.',
]

const ownRows = ['Toko Sinar Jaya', 'Apotek Sehat', 'Warung Berkah', 'Studio Rupa']

/** Two businesses side by side: yours is readable, the other is sealed off. */
function SeparationVisual() {
  return (
    <div className="lp-sep" aria-hidden="true">
      <div className="lp-sep-panel is-own">
        <span className="lp-scan" />
        <p className="lp-sep-label">Bisnis Anda</p>
        <ul>
          {ownRows.map((row, index) => (
            <motion.li
              key={row}
              initial={{ opacity: 0, x: -14 }}
              whileInView={{ opacity: 1, x: 0 }}
              viewport={{ once: true }}
              transition={{ duration: 0.5, ease, delay: 0.2 + index * 0.1 }}
            >
              <span>{row}</span>
            </motion.li>
          ))}
        </ul>
      </div>

      <motion.div
        className="lp-sep-wall"
        initial={{ scaleY: 0 }}
        whileInView={{ scaleY: 1 }}
        viewport={{ once: true }}
        transition={{ duration: 0.8, ease, delay: 0.3 }}
      >
        <motion.span
          className="lp-sep-shield"
          initial={{ scale: 0 }}
          whileInView={{ scale: 1 }}
          viewport={{ once: true }}
          transition={{ type: 'spring', stiffness: 300, damping: 15, delay: 0.9 }}
        >
          <ShieldCheck size={22} />
        </motion.span>
      </motion.div>

      <div className="lp-sep-panel is-other">
        <p className="lp-sep-label">Bisnis lain</p>
        <ul>
          {[72, 96, 64, 84].map((width, index) => (
            <li key={index}>
              <span className="lp-skeleton" style={{ width }} />
            </li>
          ))}
        </ul>
        <motion.span
          className="lp-sep-lock"
          initial={{ opacity: 0, y: 10 }}
          whileInView={{ opacity: 1, y: 0 }}
          viewport={{ once: true }}
          transition={{ duration: 0.5, ease, delay: 1.1 }}
        >
          <Lock size={18} />
          <span className="lp-sep-lock-text">Tidak bisa diakses</span>
        </motion.span>
      </div>
    </div>
  )
}

export default function Security() {
  return (
    <section className="lp-security">
      <div className="lp-wrap">
        <Reveal y={40}>
          <div className="lp-card lp-security-card">
            <div className="lp-security-copy">
              <span className="lp-kicker">Keamanan data</span>
              <WordsReveal text="Data setiap bisnis terpisah sepenuhnya." className="lp-h2" />
              <p className="lp-lead">
                Pelanggan, invoice, dan pembayaran milik satu bisnis tidak pernah bisa dilihat oleh bisnis lain.
                Pemisahannya dijaga oleh sistem di setiap akses, bukan sekadar disembunyikan di tampilan.
              </p>
              <motion.ul
                className="lp-included"
                initial="hidden"
                whileInView="shown"
                viewport={{ once: true, margin: '-40px' }}
                transition={{ staggerChildren: 0.12, delayChildren: 0.3 }}
              >
                {points.map((point) => (
                  <motion.li
                    key={point}
                    variants={{
                      hidden: { opacity: 0, x: -14 },
                      shown: { opacity: 1, x: 0, transition: { duration: 0.45, ease } },
                    }}
                  >
                    <span className="lp-included-check" aria-hidden="true">
                      <Check size={14} strokeWidth={3} />
                    </span>
                    <span>{point}</span>
                  </motion.li>
                ))}
              </motion.ul>
            </div>
            <SeparationVisual />
          </div>
        </Reveal>
      </div>
    </section>
  )
}
