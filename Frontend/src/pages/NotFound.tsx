import { Link } from 'react-router-dom'
import { useAuth } from '../context/AuthContext'
import { buttonClass } from '../components/ui/buttonStyles'

export default function NotFound() {
  const { auth } = useAuth()
  const home = auth ? '/dashboard' : '/'
  return (
    <main className="flex min-h-screen items-center justify-center p-6">
      <div className="glass max-w-md rounded-2xl p-8 text-center">
        <p className="text-[13px] font-semibold text-brand">404</p>
        <h1 className="mt-2 text-xl font-semibold text-ink">Halaman tidak ditemukan</h1>
        <p className="mt-3 text-sm text-body">Alamat yang Anda buka tidak tersedia atau sudah dipindahkan.</p>
        <Link
          to={home}
          className={buttonClass('primary', 'mt-6')}
        >
          {auth ? 'Kembali ke dashboard' : 'Kembali ke beranda'}
        </Link>
      </div>
    </main>
  )
}
