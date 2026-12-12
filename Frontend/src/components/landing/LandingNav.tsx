import { useState } from 'react'
import { Link } from 'react-router-dom'
import { motion, useMotionValueEvent, useScroll } from 'motion/react'
import { Moon, Sun } from 'lucide-react'
import logo from '../../assets/logo_paylanggan.png'
import { navLinks } from '../../data/navigation'
import { useAuth } from '../../context/AuthContext'
import { useTheme } from '../../context/ThemeContext'
import { ease } from './motion'

/** Full-width bar: clear over the hero, a paper backdrop and hairline once the page scrolls. */
export default function LandingNav() {
  const { auth } = useAuth()
  const { theme, toggleTheme } = useTheme()
  const { scrollY } = useScroll()
  const [scrolled, setScrolled] = useState(false)

  useMotionValueEvent(scrollY, 'change', (latest) => setScrolled(latest > 24))

  const isDark = theme === 'dark'

  return (
    <motion.header
      className={`lp-nav ${scrolled ? 'is-scrolled' : ''}`}
      initial={{ y: -40, opacity: 0 }}
      animate={{ y: 0, opacity: 1 }}
      transition={{ duration: 0.7, ease }}
    >
      <div className="lp-wrap lp-nav-bar">
        <Link to="/" className="lp-brand">
          <img src={logo} alt="" className="lp-brand-mark" />
          <span>PayLanggan</span>
        </Link>

        <nav className="lp-nav-links" aria-label="Navigasi halaman">
          {navLinks.map((link) => (
            <a key={link.href} href={link.href}>
              {link.label}
            </a>
          ))}
        </nav>

        <div className="lp-nav-actions">
          <button
            type="button"
            className="lp-icon-btn"
            onClick={toggleTheme}
            aria-label={isDark ? 'Aktifkan mode terang' : 'Aktifkan mode gelap'}
            title={isDark ? 'Mode terang' : 'Mode gelap'}
          >
            {isDark ? <Sun size={17} aria-hidden="true" /> : <Moon size={17} aria-hidden="true" />}
          </button>
          {auth ? (
            <Link to="/dashboard" className="lp-btn is-primary is-small">
              Buka dashboard
            </Link>
          ) : (
            <>
              <Link to="/login" className="lp-nav-login">
                Masuk
              </Link>
              <Link to="/register" className="lp-btn is-primary is-small">
                Daftar
              </Link>
            </>
          )}
        </div>
      </div>
    </motion.header>
  )
}
