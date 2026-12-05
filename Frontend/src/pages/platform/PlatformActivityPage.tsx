import { Link } from 'react-router-dom'
import { Ban, BadgeCheck, CalendarPlus, CreditCard, PlayCircle, Receipt, UserCog, type LucideIcon } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import ActivityFeed from '../../components/activity/ActivityFeed'
import ErrorMessage from '../../components/ui/ErrorMessage'
import Pagination from '../../components/ui/Pagination'
import { useAuth } from '../../context/AuthContext'
import { usePagedList } from '../../hooks/usePagedList'
import { listAdminActivity } from '../../lib/api'
import { platformActivityDescription } from '../../lib/platformAdmin'

const icons: Record<string, LucideIcon> = {
  suspend_business: Ban,
  reactivate_business: PlayCircle,
  mark_platform_invoice_paid: Receipt,
  extend_platform_subscription: CalendarPlus,
  resolve_platform_charge: CreditCard,
  platform_duplicate_payment: CreditCard,
  create_super_admin: UserCog,
  deactivate_super_admin: UserCog,
}

/** Everything a Super Admin changed, newest first. */
export default function PlatformActivityPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const list = usePagedList(token ? (page, signal) => listAdminActivity(token, { page }, signal) : null, [token], 'Aktivitas platform gagal dimuat.')
  return (
    <div>
      <DashboardPageHeader title="Aktivitas platform" description="Catatan setiap perubahan yang dilakukan super admin. Catatan ini tidak bisa diubah atau dihapus." />
      <ErrorMessage message={list.error} className="mb-4" />
      <ActivityFeed
        loading={list.loading}
        empty="Belum ada aktivitas super admin."
        items={list.items.map((entry) => ({
          id: entry.id,
          createdAt: entry.created_at,
          actor: entry.actor_name ?? 'Sistem',
          description: platformActivityDescription(entry),
          icon: icons[entry.action] ?? BadgeCheck,
          context: entry.business_id && entry.business_name
            ? <Link to={`/dashboard/platform/bisnis/${entry.business_id}`} className="font-medium text-brand hover:underline dark:text-blue-300">Buka {entry.business_name}</Link>
            : undefined,
        }))}
      />
      <Pagination page={list.page} totalPages={list.totalPages} total={list.total} noun="aktivitas" onPage={list.setPage} />
    </div>
  )
}
