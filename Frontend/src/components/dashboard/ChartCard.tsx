import type { ReactNode } from 'react'
import GlassPanel from '../ui/GlassPanel'
import Skeleton from '../ui/Skeleton'

interface ChartCardProps {
  title: string
  caption: string
  /** Headline number above the chart; leave out for a chart on its own. */
  total?: string
  comparison?: ReactNode
  /** Sits right of the title, e.g. an InfoPopover. */
  info?: ReactNode
  loading: boolean
  error?: string | null
  onRetry?: () => void
  className?: string
  children: ReactNode
}

/** A titled chart panel. Used by the business summary and the platform console. */
export default function ChartCard({ title, caption, total, comparison, info, loading, error, onRetry, className = '', children }: ChartCardProps) {
  return (
    <GlassPanel className={`flex min-w-0 flex-col ${className}`}>
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-sm font-semibold">{title}</h2>
        {info}
      </div>
      <p className="mt-1 text-xs leading-5 text-body">{caption}</p>
      {loading ? (
        <div role="status" aria-label={`Memuat ${title}`} className="mt-4">
          {total !== undefined && <Skeleton className="mb-6 h-9 w-36" />}
          <Skeleton className="h-[clamp(240px,22vw,340px)] w-full" />
        </div>
      ) : error ? (
        <div role="alert" className="flex min-h-[340px] flex-1 flex-col items-center justify-center gap-4 text-center">
          <p className="text-sm text-red-600">{error}</p>
          {onRetry && <button type="button" onClick={onRetry} className="rounded-[8px] border border-border px-4 py-2 text-sm font-semibold focus-visible:outline-2 focus-visible:outline-brand">Coba lagi</button>}
        </div>
      ) : (
        <>
          {total !== undefined && <p className="tabular mt-4 break-words text-[clamp(24px,1.7vw,36px)] font-bold leading-tight">{total}</p>}
          {comparison && <div className="mt-1.5">{comparison}</div>}
          <div className="mt-4 flex min-h-0 flex-1 flex-col">{children}</div>
        </>
      )}
    </GlassPanel>
  )
}
