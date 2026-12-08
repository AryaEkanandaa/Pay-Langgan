import { useCallback, useContext, useEffect, useRef, useState } from 'react'
import { BadgeCheck, CreditCard, FileCheck2, History, LayoutGrid, Repeat, Ticket, UserCog, Users, type LucideIcon } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import ActivityFeed from '../../components/activity/ActivityFeed'
import EmptyState from '../../components/ui/EmptyState'
import Pagination from '../../components/ui/Pagination'
import Select from '../../components/ui/Select'
import SubmitButton from '../../components/ui/SubmitButton'
import TextButton from '../../components/ui/TextButton'
import { useAuth } from '../../context/AuthContext'
import { NavNotificationsContext } from '../../hooks/useNavNotifications'
import { ApiError, getNotificationCounts, listAuditLogs, listBusinessUsers, type AuditLogEntry, type UserDTO } from '../../lib/api'
import { activityActor, activityDescription, activityGroupOf, activityGroups, roleNames } from '../../lib/activityLabels'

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

/** Chronological log of what the team did, for admins; finance can read it too. */
export default function AktivitasPage() {
  const { auth } = useAuth()
  const token = auth?.token
  // Only admins can list the team; finance filters by action only.
  const canFilterMember = auth?.user.role === 'admin'
  const [items, setItems] = useState<AuditLogEntry[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [member, setMember] = useState('')
  const [group, setGroup] = useState('')
  const [members, setMembers] = useState<UserDTO[]>([])
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [loadedThrough, setLoadedThrough] = useState<string | null>(null)
  const markSeen = useContext(NavNotificationsContext)?.markActivitySeen
  // Ticks so the feed's relative times ("5 menit lalu") stay current.
  const [, setNow] = useState(() => new Date())
  const latestRequest = useRef(0)

  useEffect(() => {
    if (!token || !canFilterMember) return
    listBusinessUsers(token).then(setMembers).catch(() => setMembers([]))
  }, [token, canFilterMember])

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
      // Server time before the list request: entries arriving later stay new.
      const counts = await getNotificationCounts(token).catch(() => null)
      const result = await listAuditLogs(token, { page, limit: PAGE_SIZE, user_id: member || undefined, action: actions })
      if (requestID !== latestRequest.current) return
      setLoadedThrough(counts?.checked_at ?? null)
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

  // Once the list is on screen, clear the sidebar's Aktivitas number.
  useEffect(() => {
    if (isLoading || error || !loadedThrough || !markSeen) return
    const controller = new AbortController()
    void markSeen(loadedThrough, controller.signal).catch(() => { /* Retried on the next visit; keep the last known number. */ })
    return () => controller.abort()
  }, [isLoading, error, loadedThrough, markSeen])

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const filtered = Boolean(member || group)
  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader title="Aktivitas" description="Catatan perubahan yang dilakukan anggota tim di bisnis ini." />

      <div className="mb-4 flex flex-wrap items-center gap-3">
        {canFilterMember && (
          <div className="w-full sm:w-[240px]">
            <Select label="Filter anggota" hideLabel value={member} onChange={event => { setMember(event.target.value); setPage(1) }}>
              <option value="">Semua anggota</option>
              {members.map(item => <option key={item.id} value={item.id}>{`${item.name} (${roleNames[item.role]})${item.active === false ? ' · nonaktif' : ''}`}</option>)}
            </Select>
          </div>
        )}
        <div className="w-full sm:w-[220px]">
          <Select label="Filter jenis aksi" hideLabel value={group} onChange={event => { setGroup(event.target.value); setPage(1) }}>
            <option value="">Semua aksi</option>
            {activityGroups.map(item => <option key={item.value} value={item.value}>{item.label}</option>)}
          </Select>
        </div>
        {filtered && <TextButton onClick={() => { setMember(''); setGroup(''); setPage(1) }}>Hapus filter</TextButton>}
      </div>

      {error ? (
        <div role="alert">
          <EmptyState
            title="Aktivitas tim gagal dimuat."
            description={error}
            action={<SubmitButton type="button" variant="secondary" onClick={() => void load()}>Coba lagi</SubmitButton>}
          />
        </div>
      ) : (
        <ActivityFeed
          loading={isLoading}
          items={items.map(entry => ({
            id: entry.id,
            createdAt: entry.created_at,
            actor: activityActor(entry),
            description: <>{activityDescription(entry)}{entry.actor && !entry.actor.active && <span className="text-body"> · akses sudah dicabut</span>}</>,
            icon: groupIcons[activityGroupOf(entry.action)] ?? History,
          }))}
          empty={<EmptyState
            icon={History}
            title={filtered ? 'Tidak ada aktivitas yang cocok dengan filter.' : 'Belum ada aktivitas tim.'}
            description={filtered ? 'Ubah atau hapus filter untuk melihat aktivitas lain.' : 'Perubahan pada pelanggan, langganan, invoice, katalog, kupon, tim, dan payment gateway akan tercatat di sini.'}
          />}
        />
      )}

      {!error && <Pagination page={page} totalPages={totalPages} total={total} noun="aktivitas" disabled={isLoading} onPage={setPage} />}
    </div>
  )
}
