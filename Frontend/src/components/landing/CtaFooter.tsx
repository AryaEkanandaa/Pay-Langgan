import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ArrowRight, Mail } from 'lucide-react'
import logo from '../../assets/logo_paylanggan.png'
import { navLinks } from '../../data/navigation'
import { Reveal } from './motion'

/**
 * Closing call to action and site footer in one dark panel. The email typed
 * here goes to /register in router state (never the URL) and prefills the form.
 */
export default function CtaFooter() {
  const navigate = useNavigate()
  const [email, setEmail] = useState('')

  function handleSubmit(event: FormEvent) {
    event.preventDefault()
    navigate('/register', { state: { email: email.trim() } })
  }

  return (
    <footer className="lp-ctafoot">
      <div className="lp-wrap">
        <div className="lp-ctafoot-panel">
          <svg className="lp-ctafoot-sweep" viewBox="0 0 1200 520" preserveAspectRatio="none" aria-hidden="true">
            <defs>
              <linearGradient id="lp-sweep-fill" x1="0" y1="1" x2="1" y2="0">
                <stop offset="0" stopColor="#3654ff" stopOpacity="0" />
                <stop offset="0.55" stopColor="#3654ff" stopOpacity="0.22" />
                <stop offset="1" stopColor="#3654ff" stopOpacity="0.05" />
              </linearGradient>
              <linearGradient id="lp-sweep-line" x1="0" y1="1" x2="1" y2="0">
                <stop offset="0" stopColor="#5b7cff" stopOpacity="0" />
                <stop offset="0.5" stopColor="#7f9cff" stopOpacity="0.9" />
                <stop offset="1" stopColor="#7f9cff" stopOpacity="0.15" />
              </linearGradient>
            </defs>
            <path d="M260 520 C 560 470, 700 180, 1200 120 L1200 520 Z" fill="url(#lp-sweep-fill)" />
            <path d="M260 520 C 560 470, 700 180, 1200 120" fill="none" stroke="url(#lp-sweep-line)" strokeWidth="1.5" />
          </svg>

          <div className="lp-ctafoot-top">
            <Link to="/" className="lp-brand lp-ctafoot-brand">
              <img src={logo} alt="" className="lp-brand-mark" />
              <span>PayLanggan</span>
            </Link>
            <nav className="lp-ctafoot-links" aria-label="Tautan bawah">
              {navLinks.map((link) => (
                <a key={link.href} href={link.href}>
                  {link.label}
                </a>
              ))}
            </nav>
          </div>

          <div className="lp-ctafoot-main">
            <div className="lp-ctafoot-copy">
              <Reveal>
                <h2 className="lp-h2">Mulai tagih pelanggan Anda bulan ini.</h2>
              </Reveal>
              <Reveal delay={0.2}>
                <p className="lp-ctafoot-lead">
                  Daftarkan bisnis, hubungkan Xendit atau Midtrans, dan invoice pertama siap terbit hari ini juga.
                </p>
              </Reveal>
            </div>

            <Reveal delay={0.3}>
              <form className="lp-ctafoot-form" onSubmit={handleSubmit}>
                <label htmlFor="lp-ctafoot-email" className="sr-only">
                  Email kerja
                </label>
                <div className="lp-ctafoot-field">
                  <Mail size={18} aria-hidden="true" />
                  <input
                    id="lp-ctafoot-email"
                    type="email"
                    autoComplete="email"
                    placeholder="nama@bisnis.co.id"
                    value={email}
                    onChange={(event) => setEmail(event.target.value)}
                  />
                </div>
                <button type="submit" className="lp-ctafoot-submit">
                  Daftarkan bisnis <ArrowRight size={17} aria-hidden="true" />
                </button>
              </form>
            </Reveal>
          </div>

          <div className="lp-ctafoot-bottom">
            <p>© {new Date().getFullYear()} PayLanggan</p>
            <Link to="/login" className="lp-ctafoot-login">
              Sudah punya akun? Masuk
            </Link>
          </div>
        </div>
      </div>
    </footer>
  )
}
