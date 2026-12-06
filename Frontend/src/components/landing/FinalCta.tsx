import { Link } from 'react-router-dom'
import { ArrowRight } from 'lucide-react'
import logo from '../../assets/logo_paylanggan.png'
import { navLinks } from '../../data/navigation'
import { Magnetic, Reveal, WordsReveal } from './motion'

export function FinalCta() {
  return (
    <section className="lp-cta">
      <div className="lp-wrap">
        <div className="lp-cta-panel">
          <div className="lp-backdrop" aria-hidden="true">
            <span className="lp-glow is-1" />
            <span className="lp-glow is-2" />
          </div>
          <div className="lp-cta-inner">
            <WordsReveal text="Mulai tagih pelanggan Anda bulan ini." className="lp-h2" />
            <Reveal delay={0.2}>
              <p className="lp-lead">
                Daftarkan bisnis, hubungkan Xendit atau Midtrans, dan invoice pertama siap terbit hari ini juga.
              </p>
            </Reveal>
            <Reveal delay={0.35}>
              <div className="lp-hero-actions" style={{ justifyContent: 'center' }}>
                <Magnetic>
                  <Link to="/register" className="lp-btn is-primary">
                    Daftarkan bisnis <ArrowRight size={17} aria-hidden="true" />
                  </Link>
                </Magnetic>
                <Link to="/login" className="lp-cta-link">
                  Sudah punya akun? Masuk
                </Link>
              </div>
            </Reveal>
          </div>
        </div>
      </div>
    </section>
  )
}

export function LandingFooter() {
  return (
    <footer className="lp-footer">
      <div className="lp-wrap lp-footer-row">
        <Link to="/" className="lp-brand">
          <img src={logo} alt="" className="lp-brand-mark" />
          <span>PayLanggan</span>
        </Link>
        <nav className="lp-footer-links" aria-label="Tautan bawah">
          {navLinks.map((link) => (
            <a key={link.href} href={link.href}>
              {link.label}
            </a>
          ))}
        </nav>
        <p>© {new Date().getFullYear()} PayLanggan</p>
      </div>
    </footer>
  )
}
