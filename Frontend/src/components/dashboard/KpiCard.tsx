import type { ReactNode } from 'react'
import Skeleton from '../ui/Skeleton'

interface KpiCardProps {
  label: string
  value: ReactNode
  caption?: ReactNode
  loading?: boolean
  /** Sits right of the label, e.g. an InfoPopover. */
  info?: ReactNode
  /** Under the number, e.g. a ComparisonNote. */
  comparison?: ReactNode
  /** sm: a short word or status instead of a number. */
  size?: 'lg' | 'sm'
  className?: string
}

/** One headline number. Every dashboard (business and platform) uses this card. */
export default function KpiCard({ label, value, caption, loading = false, info, comparison, size = 'lg', className = '' }: KpiCardProps) {
  return (
    <div className={`glass @container min-w-0 rounded-xl p-4 text-ink ${className}`}>
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-xs font-semibold">{label}</h2>
        {info}
      </div>
      {loading ? (
        <Skeleton className={size === 'lg' ? 'mt-3 h-10 w-28' : 'mt-3 h-6 w-24'} />
      ) : size === 'lg' ? (
        <p className="tabular mt-3 text-[clamp(18px,11cqi,40px)] font-bold leading-tight">{value}</p>
      ) : (
        <div className="mt-3 break-words text-[16px] font-semibold leading-snug">{value}</div>
      )}
      {comparison && !loading && <div className="mt-1.5">{comparison}</div>}
      {caption && <p className="mt-3 text-xs leading-5 text-body">{caption}</p>}
    </div>
  )
}
