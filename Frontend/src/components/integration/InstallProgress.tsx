import { useEffect, useRef, useState } from 'react'
import GlassPanel from '../ui/GlassPanel'
import { readingStepIndex, type InstallStep } from '../../lib/embedInstall'

interface InstallProgressProps {
  steps: InstallStep[]
  /** Step id that just turned done after "Periksa sekarang"; its number pops in on the filled circle. */
  justDone?: string | null
}

/**
 * The three install steps, each a link to its card. The one emphasised element on the page.
 *
 * From the `sm` width, where the steps sit in one row, the bar sticks to the top while the
 * page scrolls. Once stuck it hides the status lines to take less room, and the step whose
 * card is being read gets a light background. The bar keeps its full height in the layout
 * while stuck, so the page below does not jump when it shrinks.
 */
export default function InstallProgress({ steps, justDone }: InstallProgressProps) {
  const current = steps.findIndex((step) => !step.done)
  const wrapRef = useRef<HTMLDivElement>(null)
  const panelRef = useRef<HTMLDivElement>(null)
  const [stuck, setStuck] = useState(false)
  const [reading, setReading] = useState(0)
  const [fullHeight, setFullHeight] = useState<number | null>(null)
  const ids = steps.map((step) => step.id).join(',')

  useEffect(() => {
    let frame = 0
    const measure = () => {
      frame = 0
      const wrap = wrapRef.current
      const panel = panelRef.current
      if (!wrap || !panel) return
      const style = getComputedStyle(wrap)
      const sticky = style.position === 'sticky'
      const isStuck = sticky && window.scrollY > 0
        && wrap.getBoundingClientRect().top <= parseFloat(style.top) + 0.5
      setStuck(isStuck)
      if (!isStuck) setFullHeight(panel.offsetHeight)

      const tops = ids.split(',').map((id) => document.getElementById(`langkah-${id}`)?.getBoundingClientRect().top ?? Infinity)
      const line = (sticky ? panel.getBoundingClientRect().bottom : 0) + 80
      const atBottom = window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 2
      setReading(readingStepIndex(tops, line, atBottom))
    }
    const schedule = () => { if (!frame) frame = requestAnimationFrame(measure) }
    measure()
    window.addEventListener('scroll', schedule, { passive: true })
    window.addEventListener('resize', schedule)
    return () => {
      window.removeEventListener('scroll', schedule)
      window.removeEventListener('resize', schedule)
      if (frame) cancelAnimationFrame(frame)
    }
  }, [ids])

  return <div ref={wrapRef} className="pointer-events-none z-20 sm:sticky sm:top-[72px] md:top-4"
    style={stuck && fullHeight ? { minHeight: fullHeight } : undefined}>
    <div ref={panelRef} className="pointer-events-auto">
      <GlassPanel className={`!p-4 transition-[padding,box-shadow] duration-200 motion-reduce:transition-none sm:!px-6 ${stuck ? 'sm:!py-3 shadow-[0_10px_28px_-14px_rgba(15,23,42,0.28)]' : 'sm:!py-5'}`}>
        <ol aria-label="Progres pemasangan" className="flex flex-col gap-4 sm:flex-row sm:items-center sm:gap-0">
          {steps.map((step, index) => {
            const last = index === steps.length - 1
            // The line after a done step is blue: solid when the next step is done too,
            // fading toward the next step while that one is still open.
            const line = step.done ? (steps[index + 1]?.done ? 'full' : 'toward') : 'none'
            const here = stuck && index === reading
            return <li key={step.id} className={`relative flex min-w-0 items-center ${last ? '' : 'sm:flex-1'}`}>
              {!last && <span aria-hidden="true" className="absolute left-4 top-9 -bottom-3 w-0.5 -translate-x-1/2 overflow-hidden rounded-full bg-line sm:hidden dark:bg-slate-700">
                <span className={`block size-full origin-top transition-transform duration-500 ease-out motion-reduce:transition-none ${line === 'toward' ? 'bg-linear-to-b from-brand to-brand/15 dark:from-blue-400 dark:to-blue-400/15' : 'bg-brand dark:bg-blue-400'} ${line === 'none' ? 'scale-y-0' : 'scale-y-100'}`} />
              </span>}
              <a href={`#langkah-${step.id}`} aria-current={index === current ? 'step' : undefined}
                className={`group flex min-w-0 items-center gap-3 rounded-[8px] py-1 pl-1 pr-2 transition-colors duration-200 motion-reduce:transition-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand ${here ? 'bg-brand/[0.07] dark:bg-blue-400/[0.12]' : ''}`}>
                <span aria-hidden="true" className={`flex size-8 shrink-0 items-center justify-center rounded-full text-[14px] font-bold transition-colors ${step.done
                  ? 'bg-brand text-white dark:bg-blue-500'
                  : index === current ? 'border-2 border-brand text-brand dark:border-blue-400 dark:text-blue-300' : 'doc-line border text-body'}`}>
                  <span key={justDone === step.id ? 'pop' : 'still'} className={`inline-block ${justDone === step.id ? 'install-step-pop' : ''}`}>{index + 1}</span>
                </span>
                <span className="min-w-0">
                  <span className={`block text-[14px] font-semibold group-hover:text-brand dark:group-hover:text-blue-300 ${here ? 'text-brand dark:text-blue-300' : 'text-ink'}`}>{step.label}</span>
                  <span className={`grid transition-[grid-template-rows,opacity] duration-200 motion-reduce:transition-none ${stuck ? 'grid-rows-[1fr] sm:grid-rows-[0fr] sm:opacity-0' : 'grid-rows-[1fr]'}`}>
                    <span className="block overflow-hidden text-[13px] leading-5 text-body"><span className="sr-only">{step.done ? 'Selesai: ' : 'Belum selesai: '}</span>{step.status}</span>
                  </span>
                </span>
              </a>
              {!last && <span aria-hidden="true" className="mx-3 hidden h-0.5 min-w-6 flex-1 overflow-hidden rounded-full bg-line sm:block dark:bg-slate-700">
                <span className={`block size-full origin-left transition-transform duration-500 ease-out motion-reduce:transition-none ${line === 'toward' ? 'bg-linear-to-r from-brand to-brand/15 dark:from-blue-400 dark:to-blue-400/15' : 'bg-brand dark:bg-blue-400'} ${line === 'none' ? 'scale-x-0' : 'scale-x-100'}`} />
              </span>}
            </li>
          })}
        </ol>
      </GlassPanel>
    </div>
  </div>
}
