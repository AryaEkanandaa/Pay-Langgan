import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'

interface EmptyStateProps {
  title: string
  description?: ReactNode
  icon?: LucideIcon
  /** A button or link, e.g. "Tambah pelanggan". */
  action?: ReactNode
  /** Leave false when the state already sits inside a card. */
  card?: boolean
  className?: string
}

/** What a list shows when it has nothing to show. */
export default function EmptyState({ title, description, icon: Icon, action, card = true, className = '' }: EmptyStateProps) {
  return (
    <div className={`flex min-h-[160px] flex-col items-center justify-center gap-2 px-6 py-8 text-center ${card ? 'glass rounded-2xl' : ''} ${className}`}>
      {Icon && <Icon size={24} aria-hidden="true" className="mb-1 text-brand dark:text-blue-300" />}
      <p className="text-[15px] font-semibold text-ink">{title}</p>
      {description && <p className="max-w-md text-[13px] text-body">{description}</p>}
      {action && <div className="mt-2">{action}</div>}
    </div>
  )
}
