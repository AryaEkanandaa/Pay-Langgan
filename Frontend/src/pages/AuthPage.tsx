import { useEffect } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { MotionConfig } from 'motion/react'
import AuthSlider, { type AuthMode } from '../components/auth/AuthSlider'

/** /login and /register: one mounted card, so switching slides instead of reloading. */
export default function AuthPage() {
  const location = useLocation()
  const navigate = useNavigate()
  const mode: AuthMode = location.pathname.startsWith('/register') ? 'register' : 'login'

  useEffect(() => {
    const previous = document.title
    document.title = `${mode === 'login' ? 'Masuk' : 'Daftar'} · PayLanggan`
    return () => {
      document.title = previous
    }
  }, [mode])

  return (
    <MotionConfig reducedMotion="user">
      <div className="flex min-h-screen items-center justify-center px-4 py-10">
        <AuthSlider mode={mode} onSwitch={(next) => navigate(next === 'login' ? '/login' : '/register')} />
      </div>
    </MotionConfig>
  )
}
