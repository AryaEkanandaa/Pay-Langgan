import { Link } from 'react-router-dom'
import Logo from '../ui/Logo'
import { navLinks } from '../../data/navigation'
import { useAuth } from '../../context/AuthContext'

/** Landing navigation. It sits on the dark hero, so every colour is light. */
export default function Navbar() {
  const { auth } = useAuth()

  return (
    <header className="lp-nav">
      <div className="lp-wrap lp-nav-row">
        <Logo variant="light" />

        <nav className="lp-nav-links" aria-label="Navigasi halaman">
          {navLinks.map((link) => (
            <a key={link.href} href={link.href}>
              {link.label}
            </a>
          ))}
        </nav>

        <div className="lp-nav-actions">
          {auth ? (
            <Link to="/dashboard" className="lp-btn is-light is-small">
              Buka dashboard
            </Link>
          ) : (
            <>
              <Link to="/login" className="lp-nav-login">
                Masuk
              </Link>
              <Link to="/register" className="lp-btn is-light is-small">
                Daftar
              </Link>
            </>
          )}
        </div>
      </div>
    </header>
  )
}
