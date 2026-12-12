import { useState, type FormEvent } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import Input from '../ui/Input'
import SubmitButton from '../ui/SubmitButton'
import GoogleButton from '../ui/GoogleButton'
import { signup, ApiError } from '../../lib/api'
import { useAuth } from '../../context/AuthContext'
import AuthDivider from './AuthDivider'

export default function RegisterForm() {
  const navigate = useNavigate()
  const location = useLocation()
  const { login: setAuth } = useAuth()

  const [businessName, setBusinessName] = useState('')
  const [name, setName] = useState('')
  // The landing footer passes the typed email in router state, never in the URL.
  const [email, setEmail] = useState(() => {
    const prefill = (location.state as { email?: unknown } | null)?.email
    return typeof prefill === 'string' ? prefill : ''
  })
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [isSubmitting, setIsSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    setIsSubmitting(true)

    try {
      const result = await signup({
        business_name: businessName,
        name,
        email,
        password,
      })
      setAuth(result)
      navigate('/dashboard/mulai', { state: { welcome: true } })
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Terjadi kesalahan, coba lagi.')
    } finally {
      setIsSubmitting(false)
    }
  }

  return (
    <>
      <h1 className="font-display text-[26px] font-bold text-neutral">Daftarkan bisnis Anda</h1>
      <p className="mt-2 text-[14px] text-neutral/60">Buat akun untuk mulai mengelola katalog, pelanggan, dan langganan.</p>

      <form onSubmit={handleSubmit} className="mt-6 space-y-3.5">
        <div className="grid gap-3.5 sm:grid-cols-2">
          <Input
            id="signup_business_name"
            label="Nama bisnis"
            type="text"
            variant="dark"
            placeholder="PT Bisnis Anda"
            autoComplete="organization"
            required
            value={businessName}
            onChange={(event) => setBusinessName(event.target.value)}
          />
          <Input
            id="signup_name"
            label="Nama Anda"
            type="text"
            variant="dark"
            placeholder="Nama lengkap"
            autoComplete="name"
            required
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
        </div>
        <Input
          id="signup_email"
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
          id="signup_password"
          label="Password"
          type="password"
          variant="dark"
          placeholder="Minimal 8 karakter"
          autoComplete="new-password"
          minLength={8}
          maxLength={72}
          required
          value={password}
          onChange={(event) => setPassword(event.target.value)}
        />

        {error && <p className="text-[13px] text-red-400">{error}</p>}

        <SubmitButton type="submit" className="w-full" disabled={isSubmitting}>
          {isSubmitting ? 'Memproses...' : 'Daftar'}
        </SubmitButton>
      </form>

      <AuthDivider />
      <GoogleButton label="Daftar dengan Google" />
    </>
  )
}
