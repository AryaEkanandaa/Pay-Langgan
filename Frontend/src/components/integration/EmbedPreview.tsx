import type { CSSProperties, ReactNode } from 'react'
import type { Plan } from '../../lib/api'
import { buttonLabel, contrastText, safeColor, type ButtonStyle } from '../../lib/embedSnippets'
import { formatCurrency } from '../../lib/format'

export function periodLabel(plan: Plan) {
  return plan.billing_cycle === 'monthly' ? 'bulan' : 'tahun'
}

export function colorVars(color: string) {
  return { '--pl-color': safeColor(color), '--pl-on-color': contrastText(color) } as CSSProperties
}

/** Tombol seperti yang dibuat paylanggan.js untuk data-pl-style. */
export function StyledButtonPreview({ style, planName }: { style: ButtonStyle; planName: string }) {
  const text = buttonLabel(style, planName)
  if (style.variant === 'polos') {
    return <button type="button" aria-disabled="true" className="min-h-11 w-full rounded-[8px] border border-slate-300 bg-slate-100 px-4 text-[14px] font-medium text-slate-700">{text}</button>
  }
  const outline = style.variant === 'outline'
  return <button type="button" aria-disabled="true" style={colorVars(style.color)}
    className={`min-h-11 w-full rounded-[8px] border-2 border-[var(--pl-color)] px-5 text-[15px] font-semibold ${outline ? 'bg-transparent text-[var(--pl-color)]' : 'bg-[var(--pl-color)] text-[var(--pl-on-color)]'}`}>{text}</button>
}

/** Kartu harga yang meniru tampilan [data-pl-pricing] dari paylanggan.js. */
export function PricingPreview({ plans, highlight, color }: { plans: Plan[]; highlight: string | null; color: string }) {
  if (!plans.length) return <p className="p-4 text-center text-[13px] text-slate-500">Paket belum tersedia.</p>
  return <div role="list" aria-label="Preview tabel harga" style={colorVars(color)} className="grid gap-3 [grid-template-columns:repeat(auto-fit,minmax(min(100%,200px),1fr))]">
    {plans.map((plan) => {
      const popular = plan.id === highlight
      return <div role="listitem" key={plan.id} className={`flex min-w-0 flex-col gap-2.5 rounded-xl bg-white p-4 text-left ${popular ? 'border-2 border-[var(--pl-color)] shadow-[0_14px_36px_rgba(15,23,42,.12)]' : 'border border-slate-200 shadow-sm'}`}>
        <div className="flex min-h-6 flex-wrap gap-1.5">
          {popular && <span className="inline-flex items-center rounded-full bg-[var(--pl-color)] px-2.5 py-0.5 text-[12px] font-semibold text-[var(--pl-on-color)]">Paling populer</span>}
          {plan.trial_days > 0 && <span className="inline-flex items-center rounded-full bg-slate-100 px-2.5 py-0.5 text-[12px] font-semibold text-slate-700">Trial {plan.trial_days} hari</span>}
        </div>
        <p className="break-words text-[15px] font-semibold text-slate-900">{plan.name}</p>
        <p className="text-[24px] font-bold leading-tight tracking-tight text-slate-900">{formatCurrency(plan.price)}<span className="ml-1 text-[13px] font-medium tracking-normal text-slate-500">/ {periodLabel(plan)}</span></p>
        <span aria-hidden="true" className={`mt-auto flex min-h-10 items-center justify-center rounded-[8px] border-2 border-[var(--pl-color)] text-[14px] font-semibold ${popular ? 'bg-[var(--pl-color)] text-[var(--pl-on-color)]' : 'text-[var(--pl-color)]'}`}>Langganan</span>
      </div>
    })}
  </div>
}

/**
 * A browser window around the preview. The page inside is always white, like the
 * customer's website; the window chrome follows the dashboard theme.
 */
export function BrowserFrame({ origin, children }: { origin: string; children: ReactNode }) {
  const address = origin.replace(/^https?:\/\//, '') || 'website-anda.com'
  return <div className="doc-line overflow-hidden rounded-xl border bg-canvas dark:bg-slate-800/70">
    <div className="doc-line flex items-center gap-3 border-b px-3 py-2">
      <span aria-hidden="true" className="flex shrink-0 gap-1.5">
        <span className="size-2.5 rounded-full bg-slate-300 dark:bg-slate-600" />
        <span className="size-2.5 rounded-full bg-slate-300 dark:bg-slate-600" />
        <span className="size-2.5 rounded-full bg-slate-300 dark:bg-slate-600" />
      </span>
      <span className="min-w-0 flex-1 truncate rounded-[6px] bg-paper px-3 py-1 text-[12px] text-body dark:bg-slate-900">{address}</span>
    </div>
    <div className="bg-white p-4 sm:p-5" aria-live="polite">{children}</div>
  </div>
}
