import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { CircleHelp } from 'lucide-react'

interface InfoTipProps {
  /** What the tip explains; the button is read as "Info tentang {label}". */
  label: string
  children: ReactNode
  className?: string
}

/**
 * A question-mark button that explains a term. Opens on hover, focus, click or tap;
 * closes on Escape, on a click outside, or when focus leaves.
 */
export default function InfoTip({ label, children, className = '' }: InfoTipProps) {
  const id = useId(), trigger = useRef<HTMLButtonElement>(null), popup = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false), [position, setPosition] = useState({ left: 0, top: 0, arrow: 0, below: true })
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  function show() { if (timer.current) clearTimeout(timer.current); setOpen(true) }
  function hideLater() { timer.current = setTimeout(() => setOpen(false), 100) }
  useEffect(() => () => { if (timer.current) clearTimeout(timer.current) }, [])
  useEffect(() => {
    if (!open) return
    const update = () => {
      const anchor = trigger.current?.getBoundingClientRect(), panel = popup.current
      if (!anchor || !panel) return
      const below = anchor.bottom + panel.offsetHeight + 16 < innerHeight
      const center = anchor.left + anchor.width / 2
      const left = Math.max(8, Math.min(center - panel.offsetWidth / 2, innerWidth - panel.offsetWidth - 8))
      setPosition({
        left,
        top: below ? anchor.bottom + 8 : Math.max(8, anchor.top - panel.offsetHeight - 8),
        arrow: Math.max(12, Math.min(center - left, panel.offsetWidth - 12)),
        below,
      })
    }
    const outside = (event: Event) => { if (event.target instanceof Node && !trigger.current?.contains(event.target) && !popup.current?.contains(event.target)) setOpen(false) }
    const escape = (event: KeyboardEvent) => { if (event.key === 'Escape') { event.stopPropagation(); setOpen(false) } }
    update(); window.addEventListener('resize', update); window.addEventListener('scroll', update, true)
    document.addEventListener('pointerdown', outside); document.addEventListener('focusin', outside); document.addEventListener('keydown', escape, true)
    return () => { window.removeEventListener('resize', update); window.removeEventListener('scroll', update, true); document.removeEventListener('pointerdown', outside); document.removeEventListener('focusin', outside); document.removeEventListener('keydown', escape, true) }
  }, [open])
  return <>
    <button ref={trigger} type="button" aria-label={`Info tentang ${label}`} aria-describedby={open ? id : undefined}
      onMouseEnter={show} onMouseLeave={hideLater} onFocus={show} onClick={show}
      className={`relative inline-flex size-8 shrink-0 items-center justify-center rounded-full text-body transition-colors hover:bg-brand/10 hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand [@media(pointer:coarse)]:after:absolute [@media(pointer:coarse)]:after:-inset-1.5 [@media(pointer:coarse)]:after:content-[''] ${className}`}>
      <CircleHelp size={17} aria-hidden="true" />
    </button>
    {open && createPortal(<div ref={popup} id={id} role="tooltip" onMouseEnter={show} onMouseLeave={hideLater} style={{ left: position.left, top: position.top }}
      className="stat-info-popup fixed z-[60] w-[280px] max-w-[calc(100vw-16px)] rounded-xl border border-slate-200 bg-white p-4 text-left text-sm leading-6 text-slate-700 shadow-xl dark:border-slate-600 dark:bg-slate-900 dark:text-slate-200">
      <span aria-hidden="true" style={{ left: position.arrow }} className={`absolute size-2 -translate-x-1/2 rotate-45 border-slate-200 bg-white dark:border-slate-600 dark:bg-slate-900 ${position.below ? '-top-1 border-l border-t' : '-bottom-1 border-b border-r'}`} />
      {children}
    </div>, document.body)}
  </>
}
