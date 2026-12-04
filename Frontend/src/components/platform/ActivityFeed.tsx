import type { ReactNode } from 'react'
import { History, type LucideIcon } from 'lucide-react'
import Skeleton from '../ui/Skeleton'
import { absoluteTime, dayHeading, relativeTime } from '../../lib/activityLabels'

export interface FeedItem {
  id: string
  createdAt: string
  actor: string
  description: ReactNode
  /** Extra line under the sentence, e.g. the business it concerned. */
  context?: ReactNode
  icon?: LucideIcon
}

/** The day-grouped activity list used on the Aktivitas page, for the console. */
export default function ActivityFeed({ items, loading, empty }: { items: FeedItem[]; loading: boolean; empty: string }) {
  const now = new Date()
  if (loading && items.length === 0) {
    return (
      <div className="glass rounded-[12px] p-5" aria-busy="true" aria-label="Memuat aktivitas">
        {Array.from({ length: 5 }, (_, index) => (
          <div key={index} className="flex items-center gap-4 py-3">
            <Skeleton className="size-9 rounded-full" />
            <div className="flex-1 space-y-2"><Skeleton className="h-3.5 w-3/5" /><Skeleton className="h-3 w-1/4" /></div>
          </div>
        ))}
      </div>
    )
  }
  if (items.length === 0) {
    return (
      <div className="glass flex min-h-[160px] flex-col items-center justify-center gap-2 rounded-[12px] p-6 text-center">
        <History size={22} aria-hidden="true" className="text-body" />
        <p className="text-[14px] font-medium text-ink">{empty}</p>
      </div>
    )
  }
  let lastDay = ''
  return (
    <div className="glass rounded-[12px] px-5 py-2" aria-busy={loading}>
      <ol>
        {items.map((item) => {
          const heading = dayHeading(item.createdAt, now)
          const showHeading = heading !== lastDay
          lastDay = heading
          const Icon = item.icon ?? History
          return (
            <li key={item.id} className="doc-line border-b last:border-0">
              {showHeading && <h2 className="doc-line border-b pb-2 pt-4 text-[13px] font-semibold text-body">{heading}</h2>}
              <div className="flex items-start gap-4 py-4">
                <span aria-hidden="true" className="mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-full bg-brand/10 text-brand dark:text-blue-300"><Icon size={17} /></span>
                <div className="min-w-0 flex-1">
                  <p className="text-[14px] leading-6 text-ink">
                    <span className="font-semibold">{item.actor}</span> <span>{item.description}</span>
                  </p>
                  <p className="mt-0.5 text-[12px] text-body">
                    <time dateTime={item.createdAt} title={absoluteTime(item.createdAt)}>{relativeTime(item.createdAt, now)}</time>
                    <span aria-hidden="true"> · </span>
                    <span>{absoluteTime(item.createdAt)}</span>
                    {item.context && <><span aria-hidden="true"> · </span>{item.context}</>}
                  </p>
                </div>
              </div>
            </li>
          )
        })}
      </ol>
    </div>
  )
}
