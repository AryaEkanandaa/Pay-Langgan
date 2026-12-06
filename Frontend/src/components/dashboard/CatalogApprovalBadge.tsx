import StatusStamp from '../ui/StatusStamp'
import type { ApprovalStatus } from '../../lib/api'
import { catalogApprovalBadge } from '../../lib/pricingApproval'

/** "Menunggu persetujuan" or "Ditolak" on a plan, add-on or coupon, with what it means on hover. */
export default function CatalogApprovalBadge({ item }: { item: { approval_status?: ApprovalStatus; pending_pricing?: boolean } }) {
  const badge = catalogApprovalBadge(item)
  if (!badge) return null
  return (
    <span title={badge.title}>
      <StatusStamp tone={badge.tone}>{badge.label}</StatusStamp>
    </span>
  )
}
