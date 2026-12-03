import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { UNAUTHORIZED_EVENT, type UserDTO } from '../lib/api'

interface AuthState {
  token: string
  user: UserDTO
}

interface AuthContextValue {
  auth: AuthState | null
  login: (state: AuthState, remember?: boolean) => void
  logout: () => void
}

const STORAGE_KEY = 'paylanggan_auth'
/** Set when the app signs the user out because the session ended; read by the login page. */
export const SESSION_EXPIRED_KEY = 'paylanggan:session-expired'

/** Expiry of a JWT in milliseconds, or null when it cannot be read. */
function tokenExpiry(token: string): number | null {
  try {
    const payload = token.split('.')[1]
    if (!payload) return null
    const json = JSON.parse(atob(payload.replace(/-/g, '+').replace(/_/g, '/'))) as { exp?: number }
    return typeof json.exp === 'number' ? json.exp * 1000 : null
  } catch {
    return null
  }
}

function isExpired(state: AuthState) {
  const expiry = tokenExpiry(state.token)
  return expiry !== null && expiry <= Date.now()
}

function clearStoredAuth() {
  try {
    localStorage.removeItem(STORAGE_KEY)
    sessionStorage.removeItem(STORAGE_KEY)
  } catch {
    /* Storage may be unavailable. */
  }
}

function markSessionExpired() {
  try {
    sessionStorage.setItem(SESSION_EXPIRED_KEY, '1')
  } catch {
    /* Storage may be unavailable. */
  }
}

const AuthContext = createContext<AuthContextValue | null>(null)

function readStoredAuth(): AuthState | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY) ?? sessionStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const state = JSON.parse(raw) as AuthState
    if (isExpired(state)) {
      clearStoredAuth()
      markSessionExpired()
      return null
    }
    return state
  } catch {
    return null
  }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [auth, setAuth] = useState<AuthState | null>(() => readStoredAuth())

  function login(state: AuthState, remember = true) {
    setAuth(state)
    const target = remember ? localStorage : sessionStorage
    const other = remember ? sessionStorage : localStorage
    other.removeItem(STORAGE_KEY)
    target.setItem(STORAGE_KEY, JSON.stringify(state))
  }

  function logout() {
    setAuth(null)
    clearStoredAuth()
  }

  // Sign out when the server rejects the token, and when the token expires
  // while the dashboard stays open.
  useEffect(() => {
    if (!auth) return
    const expire = () => {
      markSessionExpired()
      setAuth(null)
      clearStoredAuth()
    }
    window.addEventListener(UNAUTHORIZED_EVENT, expire)
    const expiry = tokenExpiry(auth.token)
    // setTimeout only accepts delays up to about 24.8 days.
    const delay = expiry === null ? null : Math.min(Math.max(expiry - Date.now(), 0), 2_147_000_000)
    const timer = delay === null ? undefined : window.setTimeout(expire, delay)
    return () => {
      window.removeEventListener(UNAUTHORIZED_EVENT, expire)
      if (timer !== undefined) window.clearTimeout(timer)
    }
  }, [auth])

  return <AuthContext.Provider value={{ auth, login, logout }}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error('useAuth must be used within an AuthProvider')
  }
  return ctx
}
