import type { ReactNode } from 'react'

export type StampTone = 'paid' | 'waiting' | 'void' | 'info' | 'muted'

const toneClass: Record<StampTone, string> = {
  paid: 'text-paid dark:text-emerald-300',
  waiting: 'text-waiting dark:text-amber-300',
  void: 'text-void dark:text-red-300',
  info: 'text-brand dark:text-indigo-300',
  muted: 'text-body',
}

interface StatusStampProps {
  tone: StampTone
  children: ReactNode
  /** "large" is the rubber-stamp mark used once per document; "small" fits table rows. */
  size?: 'large' | 'small'
}

/**
 * Status shown the way it appears on a paper invoice: an inked stamp.
 * It is the one expressive element of the billing screens; keep everything
 * around it quiet.
 */
export default function StatusStamp({ tone, children, size = 'small' }: StatusStampProps) {
  if (size === 'large') {
    return (
      <span
        className={`inline-block -rotate-[4deg] rounded-[6px] border-2 border-current px-3 py-1 text-[14px] font-extrabold leading-tight outline outline-1 outline-offset-2 outline-current ${toneClass[tone]}`}
      >
        {children}
      </span>
    )
  }
  return (
    <span className={`inline-block whitespace-nowrap rounded-[5px] border border-current px-2 py-0.5 text-[12px] font-bold leading-tight ${toneClass[tone]}`}>
      {children}
    </span>
  )
}
