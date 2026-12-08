import { useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import Input from '../ui/Input'
import SubmitButton from '../ui/SubmitButton'
import GoogleButton from '../ui/GoogleButton'
import { login, ApiError } from '../../lib/api'
import { SESSION_EXPIRED_KEY, useAuth } from '../../context/AuthContext'
import AuthDivider from './AuthDivider'
import { returnPathAfterLogin } from '../../lib/navigation'

export default function LoginForm() {
  const navigate = useNavigate()
  const location = useLocation()
  const { login: setAuth } = useAuth()

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [totpCode, setTotpCode] = useState('')
  const [needsTotp, setNeedsTotp] = useState(false)
  const [rememberMe, setRememberMe] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [notice] = useState(() => {
    try {
      if (!sessionStorage.getItem(SESSION_EXPIRED_KEY)) return null
      sessionStorage.removeItem(SESSION_EXPIRED_KEY)
      return 'Sesi Anda telah berakhir. Silakan masuk kembali.'
    } catch {
      return null
    }
  })
  const [isSubmitting, setIsSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    setIsSubmitting(true)

    try {
      const result = await login({ email, password, ...(needsTotp ? { totp_code: totpCode } : {}) })
      setAuth(result, rememberMe)
      // Back to the page the user was on when the session ended.
      navigate(returnPathAfterLogin((location.state as { from?: unknown } | null)?.from), { replace: true })
    } catch (err) {
      if (err instanceof ApiError && err.status === 428) {
        // Super Admin: the password was right, the authenticator code is next.
        setNeedsTotp(true)
        setError(null)
      } else {
        if (needsTotp) setTotpCode('')
        setError(err instanceof ApiError ? err.message : 'Terjadi kesalahan, coba lagi.')
      }
    } finally {
      setIsSubmitting(false)
    }
  }

  return (
    <>
      <h1 className="font-display text-[26px] font-bold text-neutral">Selamat datang kembali</h1>
      <p className="mt-2 text-[14px] text-neutral/60">Masukkan email dan password untuk melanjutkan.</p>

      <form onSubmit={handleSubmit} className="mt-8 space-y-4">
        <Input
          id="login_email"
          label="Email"
          type="email"
          variant="dark"
          placeholder="nama@perusahaan.com"
          autoComplete="email"
          required
          value={email}
          onChange={(event) => setEmail(event.target.value)}
        />
        <Input
          id="login_password"
          label="Password"
          type="password"
          variant="dark"
          placeholder="••••••••"
          autoComplete="current-password"
          required
          value={password}
          onChange={(event) => setPassword(event.target.value)}
        />
        {needsTotp && (
          <Input
            id="login_totp"
            label="Kode autentikator"
            variant="dark"
            placeholder="123456"
            inputMode="numeric"
            autoComplete="one-time-code"
            pattern="[0-9 ]{6,7}"
            maxLength={7}
            required
            autoFocus
            value={totpCode}
            onChange={(event) => setTotpCode(event.target.value.replace(/[^0-9 ]/g, ''))}
          />
        )}
        {needsTotp && <p className="text-[13px] text-neutral/60">Masukkan kode 6 digit dari aplikasi autentikator Super Admin.</p>}

        <div className="flex items-center justify-between text-[13px]">
          <label className="flex items-center gap-2 text-neutral/70">
            <input
              type="checkbox"
              checked={rememberMe}
              onChange={(event) => setRememberMe(event.target.checked)}
              className="h-4 w-4 rounded border-white/30 bg-white/10 accent-brand"
            />
            Ingat saya
          </label>
          <Link to="/forgot-password" className="font-semibold text-neutral/70 hover:text-neutral">
            Lupa password?
          </Link>
        </div>

        {notice && !error && <p className="text-[13px] text-amber-300">{notice}</p>}
        {error && <p className="text-[13px] text-red-400">{error}</p>}

        <SubmitButton type="submit" className="w-full" disabled={isSubmitting}>
          {isSubmitting ? 'Memproses...' : 'Masuk'}
        </SubmitButton>
      </form>

      <AuthDivider />
      <GoogleButton label="Masuk dengan Google" />
    </>
  )
}
