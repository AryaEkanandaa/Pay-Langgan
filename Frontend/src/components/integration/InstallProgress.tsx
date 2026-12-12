import { Check } from 'lucide-react'
import GlassPanel from '../ui/GlassPanel'
import type { InstallStep } from '../../lib/embedInstall'

interface InstallProgressProps {
  steps: InstallStep[]
  /** Step id that just turned done after "Periksa sekarang"; its check mark animates in. */
  justDone?: string | null
}

/** The three install steps, each a link to its card. The one emphasised element on the page. */
export default function InstallProgress({ steps, justDone }: InstallProgressProps) {
  const lastDone = steps.reduce((last, step, index) => step.done ? index : last, -1)
  const current = steps.findIndex((step) => !step.done)
  return <GlassPanel className="!p-4 sm:!px-6 sm:!py-5">
    <ol aria-label="Progres pemasangan" className="flex flex-col gap-4 sm:flex-row sm:items-center sm:gap-0">
      {steps.map((step, index) => {
        const last = index === steps.length - 1
        const filled = index < lastDone
        return <li key={step.id} className={`relative flex min-w-0 items-center ${last ? '' : 'sm:flex-1'}`}>
          {!last && <span aria-hidden="true" className={`absolute left-4 top-9 -bottom-3 w-0.5 -translate-x-1/2 rounded-full sm:hidden ${filled ? 'bg-brand dark:bg-blue-400' : 'bg-line dark:bg-slate-700'}`} />}
          <a href={`#langkah-${step.id}`} aria-current={index === current ? 'step' : undefined}
            className="group flex min-w-0 items-center gap-3 rounded-[8px] py-1 pr-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand">
            <span aria-hidden="true" className={`flex size-8 shrink-0 items-center justify-center rounded-full text-[14px] font-bold transition-colors ${step.done
              ? 'bg-brand text-white dark:bg-blue-500'
              : index === current ? 'border-2 border-brand text-brand dark:border-blue-400 dark:text-blue-300' : 'doc-line border text-body'}`}>
              {step.done ? <Check key={justDone === step.id ? 'pop' : 'still'} size={17} strokeWidth={3} className={justDone === step.id ? 'install-step-pop' : ''} /> : index + 1}
            </span>
            <span className="min-w-0">
              <span className="block text-[14px] font-semibold text-ink group-hover:text-brand dark:group-hover:text-blue-300">{step.label}</span>
              <span className="block text-[13px] leading-5 text-body"><span className="sr-only">{step.done ? 'Selesai: ' : 'Belum selesai: '}</span>{step.status}</span>
            </span>
          </a>
          {!last && <span aria-hidden="true" className={`mx-3 hidden h-0.5 min-w-6 flex-1 rounded-full sm:block ${filled ? 'bg-brand dark:bg-blue-400' : 'bg-line dark:bg-slate-700'}`} />}
        </li>
      })}
    </ol>
  </GlassPanel>
}
