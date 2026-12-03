import { Link } from 'react-router-dom'

export default function CTA() {
  return (
    <section className="lp-cta">
      <div className="lp-wrap lp-cta-row">
        <h2 className="lp-h2 is-light">Mulai tagih pelanggan Anda bulan ini.</h2>
        <div className="lp-hero-actions">
          <Link to="/register" className="lp-btn is-brand">
            Daftarkan bisnis
          </Link>
          <Link to="/login" className="lp-link-light">
            Sudah punya akun? Masuk
          </Link>
        </div>
      </div>
    </section>
  )
}
