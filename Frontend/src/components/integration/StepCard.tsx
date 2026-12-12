import type { ReactNode } from 'react'
import GlassPanel from '../ui/GlassPanel'
import InfoTip from '../ui/InfoTip'

interface StepCardProps {
  id: string
  number: number
  title: string
  /** Explains the step in an InfoTip beside the title. */
  tip?: ReactNode
  /** Steps that cannot start yet are dimmed. */
  locked?: boolean
  children: ReactNode
}

/** One numbered install step. The progress bar links to it by id. */
export default function StepCard({ id, number, title, tip, locked = false, children }: StepCardProps) {
  const headingId = `${id}-judul`
  return <GlassPanel id={id} role="region" aria-labelledby={headingId} tabIndex={-1} className="scroll-mt-6 sm:scroll-mt-[196px] md:scroll-mt-[132px] !p-4 outline-none sm:!p-6">
    <div className="flex items-center gap-3">
      <span aria-hidden="true" className={`flex size-8 shrink-0 items-center justify-center rounded-full text-[14px] font-bold ${locked ? 'doc-line border text-body' : 'bg-brand/10 text-brand dark:bg-blue-400/15 dark:text-blue-300'}`}>{number}</span>
      <h2 id={headingId} className={`text-[16px] font-semibold ${locked ? 'text-body' : 'text-ink'}`}>{title}</h2>
      {tip && !locked && <InfoTip label={title} className="-ml-1">{tip}</InfoTip>}
    </div>
    <div className="mt-4 sm:pl-11">{children}</div>
  </GlassPanel>
}

/** A titled group inside a step, e.g. "Isi" and "Tampilan". */
export function StepSection({ title, children, className = '' }: { title: string; children: ReactNode; className?: string }) {
  return <section aria-label={title} className={`space-y-4 ${className}`}>
    <h3 className="text-[14px] font-semibold text-ink">{title}</h3>
    {children}
  </section>
}
