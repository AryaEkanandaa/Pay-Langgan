import type { UserDTO } from '../../lib/api'
import StatusStamp from '../ui/StatusStamp'
import { roleLabels } from './MemberDialogs'
import MemberMenu, { type MemberAction } from './MemberMenu'

interface MemberCardProps {
  member: UserDTO
  /** Shown only to admins, and never for the signed-in user or a revoked member. */
  onAction?: (member: UserDTO, action: MemberAction) => void
}

export default function MemberCard({ member, onAction }: MemberCardProps) {
  const initials = member.name.trim().split(/\s+/).slice(0, 2).map(part => part[0]).join('').toUpperCase()
  const inactive = member.active === false
  return <article className="min-w-0 rounded-2xl border border-slate-200 bg-paper p-4 dark:border-slate-700 dark:bg-white/5">
    <div className="flex items-center gap-3"><span aria-hidden="true" className={`flex size-10 shrink-0 items-center justify-center rounded-full text-sm font-semibold ${inactive ? 'bg-slate-200 text-body dark:bg-white/10' : 'bg-brand/10 text-brand dark:text-blue-300'}`}>{initials || '?'}</span><div className="min-w-0 flex-1"><p title={member.name} className={`truncate text-sm font-semibold ${inactive ? 'text-body' : 'text-ink'}`}>{member.name}</p><p title={member.email} className="mt-1 truncate text-xs text-body">{member.email}</p></div>{onAction && !inactive && <MemberMenu memberName={member.name} onSelect={action => onAction(member, action)} />}</div>
    <div className="mt-3 flex flex-wrap items-center gap-2"><span className={`inline-block rounded-[8px] px-3 py-1 text-xs font-semibold ${inactive ? 'bg-slate-200/70 text-body dark:bg-white/10' : 'bg-brand/10 text-brand dark:text-blue-300'}`}>{roleLabels[member.role]}</span>{inactive && <StatusStamp tone="muted">Nonaktif</StatusStamp>}</div>
  </article>
}
