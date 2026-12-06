import type { ReactNode } from 'react'

interface DashboardPageHeaderProps {
  title: ReactNode
  description?: ReactNode
  /** Beside the title, e.g. a StatusStamp. */
  badge?: ReactNode
  /** Buttons on the right of the header. */
  actions?: ReactNode
  /** Spacing below the header. */
  className?: string
}

/** The title block at the top of every dashboard page. */
export default function DashboardPageHeader({ title, description, badge, actions, className = 'mb-8' }: DashboardPageHeaderProps) {
  const heading = (
    <div className="min-w-0">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="font-display text-[24px] font-bold text-ink">{title}</h1>
        {badge}
      </div>
      {description && <p className="mt-1 text-[14px] text-body">{description}</p>}
    </div>
  )
  if (!actions) return <div className={className}>{heading}</div>
  return (
    <div className={`flex flex-wrap items-start justify-between gap-4 ${className}`}>
      {heading}
      <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>
    </div>
  )
}
