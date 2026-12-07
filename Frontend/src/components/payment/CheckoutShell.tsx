import type { ReactNode } from 'react'
import { ShieldCheck } from 'lucide-react'
import Logo from '../ui/Logo'
import CheckoutStepper from './CheckoutStepper'
import CheckoutScrollArea from './CheckoutScrollArea'

interface CheckoutShellProps {
  /** 1 to 4; the step the stepper marks as current. */
  step: number
  stepLabels?: readonly string[]
  skipCard?: boolean
  children: ReactNode
  /** Buttons above the security note at the bottom of the page. */
  actions?: ReactNode
  note?: string
}

/**
 * The full-page frame of every card checkout: logo, step indicator, scrolling
 * content and a fixed action bar. Customers paying a business and businesses
 * paying PayLanggan both use it, so the two pages always look the same.
 */
export default function CheckoutShell({ step, stepLabels, skipCard, children, actions, note = 'Pembayaran terlindungi' }: CheckoutShellProps) {
  return (
    <main className="checkout-shell flex h-dvh min-h-0 flex-col overflow-hidden text-ink">
      <header className="checkout-header relative z-20 shrink-0 border-b border-border bg-white/80 px-6 py-4 dark:bg-slate-900">
        <div className="mx-auto max-w-lg"><Logo /></div>
      </header>
      <div className="checkout-stepper-header z-10 shrink-0"><div className="mx-auto max-w-lg px-6"><CheckoutStepper currentStep={step} skipCard={skipCard} labels={stepLabels} /></div></div>
      <CheckoutScrollArea step={step}>{children}</CheckoutScrollArea>
      <footer className="checkout-footer z-10 shrink-0">
        <div className="mx-auto w-full max-w-lg px-6 py-3">
          {actions}
          <p className="mt-2 flex items-center justify-center gap-2 text-xs text-body"><ShieldCheck size={14} />{note}</p>
        </div>
      </footer>
    </main>
  )
}
