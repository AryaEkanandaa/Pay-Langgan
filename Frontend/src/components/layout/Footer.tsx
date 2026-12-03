import Logo from '../ui/Logo'
import { navLinks } from '../../data/navigation'

export default function Footer() {
  return (
    <footer className="lp-footer">
      <div className="lp-wrap lp-footer-row">
        <div>
          <Logo variant="light" />
          <p className="lp-footer-note">Manajemen langganan dan penagihan untuk bisnis B2B.</p>
        </div>
        <nav className="lp-footer-links" aria-label="Tautan bawah">
          {navLinks.map((link) => (
            <a key={link.href} href={link.href}>
              {link.label}
            </a>
          ))}
        </nav>
      </div>
      <div className="lp-wrap">
        <p className="lp-footer-copy">© {new Date().getFullYear()} PayLanggan</p>
      </div>
    </footer>
  )
}
