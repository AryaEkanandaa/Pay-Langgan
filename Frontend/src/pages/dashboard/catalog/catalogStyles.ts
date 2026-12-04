import type { StampTone } from '../../../components/ui/StatusStamp'
import type { AddOnAttachmentKind } from '../../../lib/api'

export const attachmentTone: Record<AddOnAttachmentKind, StampTone> = { mandatory: 'info', recommended: 'paid', optional: 'muted' }

export const iconButton =
  'flex h-8 w-8 items-center justify-center rounded-[8px] text-muted transition-colors hover:bg-canvas hover:text-ink focus-visible:outline-2 focus-visible:outline-brand disabled:opacity-50'

export const dashedButton =
  'flex items-center justify-center gap-1.5 rounded-[12px] border border-dashed border-border text-[13px] font-semibold text-body transition-colors hover:border-brand hover:text-brand focus-visible:outline-2 focus-visible:outline-brand dark:hover:text-indigo-300'

export const perCycle: Record<string, string> = { monthly: 'bulan', yearly: 'tahun', weekly: 'minggu', daily: 'hari' }
