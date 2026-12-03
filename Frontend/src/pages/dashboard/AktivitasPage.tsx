import { useCallback, useEffect, useRef, useState } from 'react'
import { BadgeCheck, CreditCard, FileCheck2, History, LayoutGrid, Repeat, Ticket, UserCog, Users, type LucideIcon } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import Select from '../../components/ui/Select'
import Skeleton from '../../components/ui/Skeleton'
import { useAuth } from '../../context/AuthContext'
import { ApiError, listAuditLogs, listBusinessUsers, type AuditLogEntry, type UserDTO } from '../../lib/api'
import { absoluteTime, activityActor, activityDescription, activityGroupOf, activityGroups, dayHeading, relativeTime, roleNames } from '../../lib/activityLabels'

const PAGE_SIZE = 20

const groupIcons: Record<string, LucideIcon> = {
  customer: Users,
  subscription: Repeat,
  invoice: FileCheck2,
  catalog: LayoutGrid,
  coupon: Ticket,
  team: UserCog,
  gateway: CreditCard,
  platform: BadgeCheck,
  other: History,
}

/** Chronological log of what the team did, for admins. */
export default function AktivitasPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const [items, setItems] = useState<AuditLogEntry[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [member, setMember] = useState('')
  const [group, setGroup] = useState('')
  const [members, setMembers] = useState<UserDTO[]>([])
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [now, setNow] = useState(() => new Date())
  const latestRequest = useRef(0)

  useEffect(() => {
    if (!token) return
    listBusinessUsers(token).then(setMembers).catch(() => setMembers([]))
  }, [token])

  // Keeps "5 menit lalu" current while the page stays open.
  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 60_000)
    return () => window.clearInterval(timer)
  }, [])

  const load = useCallback(async () => {
    if (!token) return
    const requestID = ++latestRequest.current
    setIsLoading(true)
    setError(null)
    try {
      const actions = activityGroups.find(item => item.value === group)?.actions.join(',')
      const result = await listAuditLogs(token, { page, limit: PAGE_SIZE, user_id: member || undefined, action: actions })
      if (requestID !== latestRequest.current) return
      setItems(result.items)
      setTotal(result.total)
      setNow(new Date())
    } catch (err) {
      if (requestID === latestRequest.current) {
        setItems([])
        setError(err instanceof ApiError ? err.message : 'Aktivitas tim gagal dimuat.')
      }
    } finally {
      if (requestID === latestRequest.current) setIsLoading(false)
    }
  }, [token, page, member, group])

  useEffect(() => { void load() }, [load])

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const filtered = Boolean(member || group)
  if (!auth) return null

  let lastDay = ''
  return (
    <div>
      <DashboardPageHeader title="Aktivitas" description="Catatan perubahan yang dilakukan anggota tim di bisnis ini." />

      <div className="mb-4 flex flex-wrap items-center gap-3">
        <div className="w-full sm:w-[240px]">
          <Select label="Filter anggota" hideLabel value={member} onChange={event => { setMember(event.target.value); setPage(1) }}>
            <option value="">Semua anggota</option>
            {members.map(item => <option key={item.id} value={item.id}>{`${item.name} (${roleNames[item.role]})${item.active === false ? ' · nonaktif' : ''}`}</option>)}
          </Select>
        </div>
        <div className="w-full sm:w-[220px]">
          <Select label="Filter jenis aksi" hideLabel value={group} onChange={event => { setGroup(event.target.value); setPage(1) }}>
            <option value="">Semua aksi</option>
            {activityGroups.map(item => <option key={item.value} value={item.value}>{item.label}</option>)}
          </Select>
        </div>
        {filtered && <button type="button" onClick={() => { setMember(''); setGroup(''); setPage(1) }} className="text-[13px] font-semibold text-brand hover:underline dark:text-blue-300">Hapus filter</button>}
      </div>

      {error ? (
        <div role="alert" className="glass flex min-h-[200px] flex-col items-center justify-center gap-3 rounded-[12px] p-6 text-center">
          <p className="text-[14px] font-medium text-ink">Aktivitas tim gagal dimuat.</p>
          <p className="text-[13px] text-body">{error}</p>
          <button type="button" onClick={() => void load()} className="doc-line h-10 rounded-[8px] border px-4 text-[14px] font-semibold text-ink transition-colors hover:bg-canvas focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand dark:hover:bg-white/10">Coba lagi</button>
        </div>
      ) : isLoading && items.length === 0 ? (
        <div className="glass rounded-[12px] p-5" aria-busy="true" aria-label="Memuat aktivitas">
          {Array.from({ length: 6 }, (_, index) => (
            <div key={index} className="flex items-center gap-4 py-3">
              <Skeleton className="size-9 rounded-full" />
              <div className="flex-1 space-y-2"><Skeleton className="h-3.5 w-3/5" /><Skeleton className="h-3 w-1/4" /></div>
            </div>
          ))}
        </div>
      ) : items.length === 0 ? (
        <div className="glass flex min-h-[200px] flex-col items-center justify-center gap-2 rounded-[12px] p-6 text-center">
          <History size={22} aria-hidden="true" className="text-body" />
          <p className="text-[14px] font-medium text-ink">{filtered ? 'Tidak ada aktivitas yang cocok dengan filter.' : 'Belum ada aktivitas tim.'}</p>
          <p className="text-[13px] text-body">{filtered ? 'Ubah atau hapus filter untuk melihat aktivitas lain.' : 'Perubahan pada pelanggan, langganan, invoice, katalog, kupon, tim, dan payment gateway akan tercatat di sini.'}</p>
        </div>
      ) : (
        <div className="glass rounded-[12px] px-5 py-2" aria-busy={isLoading}>
          <ol>
            {items.map(entry => {
              const heading = dayHeading(entry.created_at, now)
              const showHeading = heading !== lastDay
              lastDay = heading
              const Icon = groupIcons[activityGroupOf(entry.action)] ?? History
              return (
                <li key={entry.id} className="doc-line border-b last:border-0">
                  {showHeading && <h2 className="doc-line border-b pb-2 pt-4 text-[13px] font-semibold text-body">{heading}</h2>}
                  <div className="flex items-start gap-4 py-4">
                    <span aria-hidden="true" className="mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-full bg-brand/10 text-brand dark:text-blue-300"><Icon size={17} /></span>
                    <div className="min-w-0 flex-1">
                      <p className="text-[14px] leading-6 text-ink">
                        <span className="font-semibold">{activityActor(entry)}</span>{' '}
                        <span>{activityDescription(entry)}</span>
                        {entry.actor && !entry.actor.active && <span className="text-body"> · akses sudah dicabut</span>}
                      </p>
                      <p className="mt-0.5 text-[12px] text-body">
                        <time dateTime={entry.created_at} title={absoluteTime(entry.created_at)}>{relativeTime(entry.created_at, now)}</time>
                        <span aria-hidden="true"> · </span>
                        <span>{absoluteTime(entry.created_at)}</span>
                      </p>
                    </div>
                  </div>
                </li>
              )
            })}
          </ol>
        </div>
      )}

      {totalPages > 1 && !error && (
        <div className="mt-4 flex items-center justify-between text-[13px] text-body">
          <span>Halaman {page} dari {totalPages} ({total} aktivitas)</span>
          <div className="flex gap-2">
            <button type="button" onClick={() => setPage(current => Math.max(1, current - 1))} disabled={page <= 1 || isLoading} className="glass rounded-[8px] px-4 py-1.5 font-medium text-ink disabled:cursor-not-allowed disabled:opacity-50">Sebelumnya</button>
            <button type="button" onClick={() => setPage(current => Math.min(totalPages, current + 1))} disabled={page >= totalPages || isLoading} className="glass rounded-[8px] px-4 py-1.5 font-medium text-ink disabled:cursor-not-allowed disabled:opacity-50">Berikutnya</button>
          </div>
        </div>
      )}
    </div>
  )
}
