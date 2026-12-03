import type { ReactNode } from 'react'
import StatusStamp from './StatusStamp'

/** Older call sites pass success/warning/neutral; they render as the same
 *  small stamp used in the tables so every status looks alike. */
export default function StatusBadge({ children, tone = 'neutral' }: { children: ReactNode; tone?: 'success' | 'warning' | 'neutral' }) {
  const map = { success: 'paid', warning: 'waiting', neutral: 'muted' } as const
  return <StatusStamp tone={map[tone]}>{children}</StatusStamp>
}
