import { CreditCard, FileText, Mail, LayoutDashboard, Users, Repeat, LayoutGrid, Ticket, Settings, Webhook, History, type LucideIcon } from 'lucide-react'
import type { UserRole } from '../lib/api'

export interface DashboardNavItem {
  label: string
  to: string
  icon: LucideIcon
  allowedRoles?: UserRole[]
  children?: Array<{ label: string; to: string }>
}

export const dashboardNavItems: DashboardNavItem[] = [
  { label: 'Ringkasan', to: '/dashboard', icon: LayoutDashboard, allowedRoles: ['admin', 'sales', 'finance'] },
  { label: 'Pelanggan', to: '/dashboard/pelanggan', icon: Users, allowedRoles: ['admin', 'sales'] },
  { label: 'Langganan', to: '/dashboard/langganan', icon: Repeat, allowedRoles: ['admin', 'sales'] },
  { label: 'Invoice', to: '/dashboard/invoices', icon: FileText, allowedRoles: ['admin', 'sales', 'finance'] },
  { label: 'Pembayaran', to: '/dashboard/pembayaran', icon: CreditCard, allowedRoles: ['admin', 'finance'] },
  { label: 'Email Pelanggan', to: '/dashboard/email-pelanggan', icon: Mail, allowedRoles: ['admin', 'sales', 'finance'] },
  {
    label: 'Katalog',
    to: '/dashboard/katalog',
    icon: LayoutGrid,
    allowedRoles: ['admin', 'sales'],
    children: [
      { label: 'Layanan', to: '/dashboard/katalog#layanan' },
      { label: 'Produk', to: '/dashboard/katalog#produk' },
      { label: 'Plan', to: '/dashboard/katalog#plan' },
      { label: 'Add-on', to: '/dashboard/katalog#addon' },
    ],
  },
  { label: 'Kupon', to: '/dashboard/kupon', icon: Ticket, allowedRoles: ['admin', 'sales'] },
  { label: 'Aktivitas', to: '/dashboard/aktivitas', icon: History, allowedRoles: ['admin'] },
  { label: 'Webhook Logs', to: '/dashboard/webhook-logs', icon: Webhook, allowedRoles: ['admin'] },
  {
    label: 'Pengaturan',
    to: '/dashboard/pengaturan',
    icon: Settings,
    allowedRoles: ['admin'],
    children: [
      { label: 'Bisnis', to: '/dashboard/pengaturan' },
      { label: 'Payment Gateway', to: '/dashboard/pengaturan/payment-gateway' },
      { label: 'Integrasi Website', to: '/dashboard/integrasi' },
    ],
  },
]
