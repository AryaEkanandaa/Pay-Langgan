import { useEffect, useRef, type ReactNode, type RefObject } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import { ArrowLeft, ArrowRight } from 'lucide-react'
import Logo from '../ui/Logo'
import Starburst from '../ui/Starburst'
import LoginForm from './LoginForm'
import RegisterForm from './RegisterForm'

export type AuthMode = 'login' | 'register'

interface AuthSliderProps {
  mode: AuthMode
  onSwitch: (mode: AuthMode) => void
}

const ease = [0.65, 0, 0.35, 1] as const
const SLIDE = 0.7
/** The trailing edge waits this long, so the panel stretches while it moves. */
const LAG = 0.09

const panelCopy: Record<AuthMode, { title: string; text: string; question: string; action: string; target: AuthMode }> = {
  login: {
    title: 'Satu dashboard untuk seluruh langganan.',
    text: 'Katalog, pelanggan, invoice, dan pembayaran tercatat rapi di satu tempat.',
    question: 'Belum punya akun?',
    action: 'Daftar',
    target: 'register',
  },
  register: {
    title: 'Senang bertemu lagi.',
    text: 'Masuk untuk melanjutkan penagihan dan memantau pembayaran bisnis Anda.',
    question: 'Sudah punya akun?',
    action: 'Masuk',
    target: 'login',
  },
}

/**
 * Login and signup in one card. A brand panel covers the inactive form and
 * slides across when the person switches, stretching on the way like a drop.
 */
export default function AuthSlider({ mode, onSwitch }: AuthSliderProps) {
  const reduce = useReducedMotion()
  const loginRef = useRef<HTMLDivElement>(null)
  const registerRef = useRef<HTMLDivElement>(null)
  const firstRender = useRef(true)
  const isLogin = mode === 'login'
  const copy = panelCopy[mode]

  // After a switch, move focus to the form that just appeared.
  useEffect(() => {
    if (firstRender.current) {
      firstRender.current = false
      return
    }
    const target = (isLogin ? loginRef : registerRef).current
    const timer = window.setTimeout(() => target?.querySelector('input')?.focus(), reduce ? 0 : SLIDE * 1000)
    return () => window.clearTimeout(timer)
  }, [isLogin, reduce])

  // Moving right, the right edge leads; moving left, the left edge leads.
  const edge = (leads: boolean) => ({ duration: reduce ? 0 : SLIDE, ease, delay: reduce || leads ? 0 : LAG })
  const panelTransition = { left: edge(isLogin), right: edge(!isLogin) }

  const side = (active: boolean, ref: RefObject<HTMLDivElement | null>, children: ReactNode, switchTo: AuthMode) => (
    <motion.div
      ref={ref}
      inert={!active}
      aria-hidden={!active}
      initial={false}
      animate={{ opacity: active ? 1 : 0 }}
      transition={{ duration: reduce ? 0 : 0.35, delay: active && !reduce ? SLIDE * 0.55 : 0 }}
      className={`flex flex-col justify-center px-7 py-10 sm:px-12 ${active ? '' : 'max-md:hidden'}`}
    >
      <Logo variant="light" className="mb-8 self-start" />
      {children}
      <p className="mt-6 text-center text-[13px] text-neutral/60 md:hidden">
        {panelCopy[switchTo === 'login' ? 'register' : 'login'].question}{' '}
        <button type="button" onClick={() => onSwitch(switchTo)} className="font-semibold text-neutral hover:underline">
          {switchTo === 'login' ? 'Masuk' : 'Daftar'}
        </button>
      </p>
    </motion.div>
  )

  return (
    <div className="relative w-full max-w-5xl overflow-hidden rounded-[16px] bg-ink shadow-[0_40px_80px_-30px_rgba(11,13,23,0.55)] ring-1 ring-white/10">
      <div className="grid md:min-h-[640px] md:grid-cols-2">
        {side(!isLogin, registerRef, <RegisterForm />, 'login')}
        {side(isLogin, loginRef, <LoginForm />, 'register')}
      </div>

      <motion.div
        initial={false}
        animate={isLogin ? { left: '0%', right: '50%' } : { left: '50%', right: '0%' }}
        transition={panelTransition}
        className="absolute inset-y-0 hidden overflow-hidden rounded-[16px] bg-gradient-to-br from-brand to-brand-dark md:block"
      >
        <div className="pointer-events-none absolute -right-16 -top-16 h-72 w-72 rounded-full bg-violet/45 blur-3xl" />
        <div className="pointer-events-none absolute -bottom-24 -left-10 h-64 w-64 rounded-full bg-white/10 blur-3xl" />
        <Starburst className="pointer-events-none absolute -right-6 top-10 h-52 w-52 text-white/60" />

        <div className="relative flex h-full items-center justify-center px-12">
          <AnimatePresence mode="wait" initial={false}>
            <motion.div
              key={mode}
              initial={{ opacity: 0, x: isLogin ? -40 : 40 }}
              animate={{ opacity: 1, x: 0, transition: { duration: reduce ? 0 : 0.4, delay: reduce ? 0 : 0.18 } }}
              exit={{ opacity: 0, x: isLogin ? 40 : -40, transition: { duration: reduce ? 0 : 0.2 } }}
              className="max-w-[320px] text-center"
            >
              <h2 className="font-display text-[28px] font-bold leading-tight text-white">{copy.title}</h2>
              <p className="mt-4 text-[14px] leading-relaxed text-white/75">{copy.text}</p>
              <p className="mt-10 text-[13px] text-white/70">{copy.question}</p>
              <button
                type="button"
                onClick={() => onSwitch(copy.target)}
                className="mt-3 inline-flex h-11 items-center gap-2 rounded-[8px] border border-white/40 px-6 text-[14px] font-semibold text-white transition-colors hover:bg-white hover:text-brand focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
              >
                {copy.target === 'login' && <ArrowLeft size={16} aria-hidden="true" />}
                {copy.action}
                {copy.target === 'register' && <ArrowRight size={16} aria-hidden="true" />}
              </button>
            </motion.div>
          </AnimatePresence>
        </div>
      </motion.div>
    </div>
  )
}
