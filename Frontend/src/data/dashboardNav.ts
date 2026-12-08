import {
  Activity,
  BadgeCheck,
  Bell,
  Building2,
  CreditCard,
  FileText,
  Globe,
  History,
  KeyRound,
  LayoutDashboard,
  LayoutGrid,
  Mail,
  Receipt,
  Repeat,
  Settings,
  Tags,
  Ticket,
  UserCog,
  Users,
  type LucideIcon,
} from 'lucide-react'
import type { NavBadgeKey, NavSection } from '../lib/navigation'

export interface DashboardNavChild {
  label: string
  to: string
  allowedRoles: string[]
  /** The sidebar number shown beside the link. */
  badge?: NavBadgeKey
}

export interface DashboardNavItem {
  label: string
  /** For a dropdown, only a key: the button does not navigate. */
  to: string
  icon: LucideIcon
  allowedRoles: string[]
  badge?: NavBadgeKey
  /** Sub-menu shown as a dropdown under the item. */
  children?: DashboardNavChild[]
}

const catalogRoles = ['admin', 'sales']
const admin = ['admin']

/**
 * The dashboard menu, grouped by the job a person is doing: daily billing work
 * first, then what is sold, then setup that changes rarely.
 */
export const dashboardNavSections: NavSection<DashboardNavItem>[] = [
  {
    label: null,
    items: [
      { label: 'Ringkasan', to: '/dashboard', icon: LayoutDashboard, allowedRoles: ['admin', 'sales', 'finance'] },
      { label: 'Ringkasan platform', to: '/dashboard/platform', icon: Globe, allowedRoles: ['super_admin'] },
    ],
  },
  {
    label: 'Platform',
    items: [
      { label: 'Bisnis', to: '/dashboard/platform/bisnis', icon: Building2, allowedRoles: ['super_admin'] },
      { label: 'Paket platform', to: '/dashboard/platform/paket', icon: Tags, allowedRoles: ['super_admin'] },
      { label: 'Tagihan platform', to: '/dashboard/platform/tagihan', icon: Receipt, allowedRoles: ['super_admin'] },
      { label: 'Tampilan invoice', to: '/dashboard/platform/tampilan-invoice', icon: FileText, allowedRoles: ['super_admin'] },
      { label: 'Payment gateway', to: '/dashboard/platform/payment-gateway', icon: KeyRound, allowedRoles: ['super_admin'] },
      { label: 'Autopay & checkout', to: '/dashboard/platform/pembayaran', icon: CreditCard, allowedRoles: ['super_admin'] },
    ],
  },
  {
    label: 'Sistem',
    items: [
      { label: 'Kesehatan sistem', to: '/dashboard/platform/kesehatan', icon: Activity, allowedRoles: ['super_admin'] },
      { label: 'Aktivitas platform', to: '/dashboard/platform/aktivitas', icon: History, allowedRoles: ['super_admin'] },
      { label: 'Tim platform', to: '/dashboard/platform/tim', icon: UserCog, allowedRoles: ['super_admin'] },
    ],
  },
  {
    label: 'Penagihan',
    items: [
      { label: 'Pelanggan', to: '/dashboard/pelanggan', icon: Users, allowedRoles: ['admin', 'sales', 'finance'] },
      { label: 'Langganan', to: '/dashboard/langganan', icon: Repeat, allowedRoles: ['admin', 'sales'] },
      { label: 'Invoice', to: '/dashboard/invoices', icon: FileText, allowedRoles: ['admin', 'sales', 'finance'] },
      { label: 'Pembayaran', to: '/dashboard/pembayaran', icon: CreditCard, allowedRoles: ['admin', 'finance'] },
      { label: 'Email pelanggan', to: '/dashboard/email-pelanggan', icon: Mail, allowedRoles: ['admin', 'sales', 'finance'] },
    ],
  },
  {
    label: 'Produk',
    items: [
      {
        label: 'Katalog',
        to: '/dashboard/katalog',
        icon: LayoutGrid,
        allowedRoles: catalogRoles,
        children: [
          { label: 'Ringkasan', to: '/dashboard/katalog', allowedRoles: catalogRoles },
          { label: 'Layanan', to: '/dashboard/katalog/layanan', allowedRoles: catalogRoles },
          { label: 'Produk', to: '/dashboard/katalog/produk', allowedRoles: catalogRoles },
          { label: 'Plan', to: '/dashboard/katalog/plan', allowedRoles: catalogRoles },
          { label: 'Add-on', to: '/dashboard/katalog/add-on', allowedRoles: catalogRoles },
        ],
      },
      { label: 'Kupon', to: '/dashboard/kupon', icon: Ticket, allowedRoles: ['admin', 'sales'] },
      // Admins decide requests from Notifikasi; sales follow their own here.
      { label: 'Persetujuan', to: '/dashboard/persetujuan-harga', icon: BadgeCheck, allowedRoles: ['sales'] },
    ],
  },
  {
    label: 'Sistem',
    items: [
      {
        label: 'Notifikasi',
        to: '/dashboard/notifikasi',
        icon: Bell,
        allowedRoles: admin,
        children: [
          { label: 'Persetujuan', to: '/dashboard/persetujuan-harga', allowedRoles: admin, badge: 'approvals' },
          { label: 'Aktivitas', to: '/dashboard/aktivitas', allowedRoles: admin, badge: 'activity' },
          { label: 'Webhook logs', to: '/dashboard/webhook-logs', allowedRoles: admin, badge: 'webhooks' },
        ],
      },
      { label: 'Aktivitas', to: '/dashboard/aktivitas', icon: History, allowedRoles: ['finance'], badge: 'activity' },
      {
        label: 'Pengaturan bisnis',
        to: '/dashboard/pengaturan',
        icon: Settings,
        allowedRoles: admin,
        children: [
          { label: 'Umum', to: '/dashboard/pengaturan', allowedRoles: admin },
          { label: 'Payment gateway', to: '/dashboard/pengaturan/payment-gateway', allowedRoles: admin },
          { label: 'Tampilan invoice', to: '/dashboard/pengaturan/invoice', allowedRoles: admin },
          { label: 'Integrasi website', to: '/dashboard/integrasi', allowedRoles: admin },
        ],
      },
    ],
  },
]
