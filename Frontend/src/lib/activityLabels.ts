import type { AuditLogEntry, UserRole } from './api'
import { formatCurrency as rupiah } from './format'

export const roleNames: Record<UserRole, string> = { super_admin: 'Super Admin', admin: 'Admin', sales: 'Sales', finance: 'Finance' }

/** Groups shown in the "Jenis aksi" filter; each sends its actions to the API. */
export const activityGroups: Array<{ value: string; label: string; actions: string[] }> = [
  { value: 'customer', label: 'Pelanggan', actions: ['create_customer', 'update_customer', 'delete_customer', 'archive_customer', 'restore_customer'] },
  { value: 'subscription', label: 'Langganan', actions: ['create_subscription', 'cancel_subscription', 'pause_subscription', 'resume_subscription', 'add_subscription_add_on', 'remove_subscription_add_on', 'apply_subscription_coupon', 'remove_subscription_coupon', 'renew_subscription', 'set_autopay', 'customer_consented_autopay', 'autopay_outside_consent'] },
  { value: 'invoice', label: 'Invoice lunas', actions: ['mark_invoice_paid'] },
  { value: 'catalog', label: 'Katalog', actions: ['create_service', 'update_service', 'delete_service', 'create_product', 'update_product', 'delete_product', 'create_plan', 'update_plan', 'delete_plan', 'create_add_on', 'update_add_on', 'delete_add_on', 'archive_product', 'restore_product', 'archive_plan', 'restore_plan', 'archive_add_on', 'restore_add_on', 'attach_add_on', 'detach_add_on'] },
  { value: 'coupon', label: 'Kupon', actions: ['create_coupon', 'update_coupon', 'delete_coupon'] },
  { value: 'pricing', label: 'Persetujuan', actions: ['request_pricing_change', 'approve_pricing_change', 'reject_pricing_change', 'request_subscription_cancel', 'approve_subscription_cancel', 'reject_subscription_cancel'] },
  { value: 'team', label: 'Tim', actions: ['change_user_role', 'deactivate_user'] },
  { value: 'email', label: 'Email pelanggan', actions: ['queue_invoice_email', 'retry_customer_email', 'update_email_reminders', 'customer_unsubscribed_reminders', 'remove_email_suppression'] },
  { value: 'branding', label: 'Logo bisnis', actions: ['update_business_logo', 'remove_business_logo'] },
  { value: 'gateway', label: 'Payment gateway', actions: ['update_payment_gateway', 'delete_payment_gateway'] },
  { value: 'platform', label: 'Langganan PayLanggan', actions: ['resume_platform_auto_renew', 'cancel_platform_auto_renew', 'reconsent_platform_auto_renew', 'platform_trial_started', 'platform_trial_ended', 'platform_account_inactive', 'void_platform_invoice'] },
]

export function activityGroupOf(action: string) {
  return activityGroups.find(group => group.actions.includes(action))?.value ?? 'other'
}

const catalogNames: Record<string, string> = { service: 'layanan', product: 'produk', plan: 'plan', add_on: 'add-on' }
const attachmentNames: Record<string, string> = { mandatory: 'wajib', recommended: 'disarankan', optional: 'opsional' }
const providerNames: Record<string, string> = { xendit: 'Xendit', midtrans: 'Midtrans' }
const environmentNames: Record<string, string> = { sandbox: 'Sandbox', production: 'Produksi' }

function text(value: unknown) {
  return typeof value === 'string' && value.trim() ? value.trim() : ''
}

function quoted(name: string) {
  return name ? ` ${name}` : ''
}

/** Who did it: "Ayu (Sales)", or "Sistem" when no member is attached. */
export function activityActor(entry: AuditLogEntry) {
  if (!entry.actor) return 'Sistem'
  return `${entry.actor.name} (${roleNames[entry.actor.role] ?? entry.actor.role})`
}

/** What was done, as the rest of a sentence: "menandai INV-202612-0142 lunas". */
export function activityDescription(entry: AuditLogEntry) {
  const next = entry.new_value ?? {}
  const prev = entry.old_value ?? {}
  const [verb, ...rest] = entry.action.split('_')
  const type = rest.join('_')

  if (type in catalogNames && (verb === 'create' || verb === 'update' || verb === 'delete')) {
    const kind = catalogNames[type]
    if (verb === 'create') return `menambahkan ${kind}${quoted(text(next.name))}`
    if (verb === 'delete') return `menghapus ${kind}${quoted(text(prev.name))}`
    const before = text(prev.name)
    const after = text(next.name)
    return before && after && before !== after ? `mengganti nama ${kind} ${before} menjadi ${after}` : `mengubah ${kind}${quoted(after || before)}`
  }
  if (type in catalogNames && (verb === 'archive' || verb === 'restore')) {
    return `${verb === 'archive' ? 'mengarsipkan' : 'memulihkan'} ${catalogNames[type]}${quoted(text(next.name))}`
  }
  if (entry.action === 'attach_add_on' || entry.action === 'detach_add_on') {
    const addOn = text(next.add_on) || text(prev.add_on)
    const product = text(next.name) || text(prev.name)
    if (entry.action === 'detach_add_on') return `melepas add-on${quoted(addOn)} dari produk${quoted(product)}`
    const kind = attachmentNames[text(next.attachment)]
    return `menempel add-on${quoted(addOn)} ke produk${quoted(product)}${kind ? ` sebagai ${kind}` : ''}`
  }

  const subscription = (() => {
    const plan = text(next.plan)
    const customer = text(next.customer)
    if (plan && customer) return `langganan ${plan} milik ${customer}`
    return customer ? `langganan milik ${customer}` : 'sebuah langganan'
  })()

  switch (entry.action) {
    case 'create_customer': return `menambahkan pelanggan${quoted(text(next.name))}`
    case 'update_customer': {
      const before = text(prev.name)
      const after = text(next.name)
      return before && after && before !== after ? `mengganti nama pelanggan ${before} menjadi ${after}` : `mengubah data pelanggan${quoted(after || before)}`
    }
    case 'delete_customer': return `menghapus pelanggan${quoted(text(prev.name))}`
    case 'archive_customer': return `mengarsipkan pelanggan${quoted(text(next.name))}`
    case 'restore_customer': return text(next.source) === 'checkout'
      ? `memulihkan pelanggan${quoted(text(next.name))} dari arsip karena membeli lagi lewat checkout`
      : `memulihkan pelanggan${quoted(text(next.name))} dari arsip`
    case 'create_subscription': {
      const plan = text(next.plan)
      const customer = text(next.customer)
      return plan && customer ? `membuat langganan ${plan} untuk ${customer}` : 'membuat langganan baru'
    }
    case 'cancel_subscription': {
      const voided = Array.isArray(next.cancelled_invoices) ? next.cancelled_invoices.length : 0
      return voided > 0 ? `membatalkan ${subscription} beserta ${voided} invoice yang belum dibayar` : `membatalkan ${subscription}`
    }
    case 'request_subscription_cancel': return `mengajukan pembatalan ${subscription}`
    case 'approve_subscription_cancel': return `menyetujui pembatalan langganan${quoted(text(next.label))}`
    case 'reject_subscription_cancel': return `menolak pembatalan langganan${quoted(text(next.label))}`
    case 'pause_subscription': return `menjeda ${subscription}`
    case 'resume_subscription': return `melanjutkan ${subscription}`
    case 'add_subscription_add_on': return `menambahkan add-on ke ${subscription}`
    case 'remove_subscription_add_on': return `menghapus add-on dari ${subscription}`
    case 'apply_subscription_coupon': return `menerapkan kupon ke ${subscription}`
    case 'remove_subscription_coupon': return `menghapus kupon dari ${subscription}`
    case 'mark_invoice_paid': return `menandai ${text(next.number) || 'sebuah invoice'} lunas`
    case 'create_coupon': return `membuat kupon${quoted(text(next.code))}`
    case 'update_coupon': return `mengubah kupon${quoted(text(next.code) || text(prev.code))}`
    case 'delete_coupon': return `menghapus kupon${quoted(text(prev.code))}`
    case 'request_pricing_change':
    case 'approve_pricing_change':
    case 'reject_pricing_change': {
      const verb = { request: 'mengajukan', approve: 'menyetujui', reject: 'menolak' }[entry.action.split('_')[0]]
      const label = text(next.label)
      if (next.kind === 'create') {
        const noun = entry.entity_type === 'coupon' ? 'kupon' : catalogNames[entry.entity_type] ?? 'item'
        return `${verb} ${noun} baru${quoted(label)}`
      }
      const kind = entry.entity_type === 'coupon' ? 'diskon kupon' : `harga ${catalogNames[entry.entity_type] ?? 'item'}`
      return `${verb} perubahan ${kind}${quoted(label)}`
    }
    case 'change_user_role': {
      const name = text(next.name) || text(prev.name) || 'anggota'
      const before = roleNames[text(prev.role) as UserRole]
      const after = roleNames[text(next.role) as UserRole]
      return before && after ? `mengubah peran ${name} dari ${before} menjadi ${after}` : `mengubah peran ${name}`
    }
    case 'deactivate_user': return `mencabut akses ${text(prev.name) || text(next.name) || 'anggota tim'}`
    case 'update_payment_gateway': {
      const provider = providerNames[text(next.provider)] ?? text(next.provider)
      const environment = environmentNames[text(next.environment)] ?? text(next.environment)
      const target = provider ? `${provider}${environment ? ` (${environment})` : ''}` : ''
      return text(prev.provider) ? `mengubah payment gateway${target ? ` menjadi ${target}` : ''}` : `menghubungkan payment gateway${quoted(target)}`
    }
    case 'delete_payment_gateway': return `memutuskan payment gateway${quoted(providerNames[text(prev.provider)] ?? text(prev.provider))}`
    case 'renew_subscription': return `memperpanjang ${subscription}`
    case 'set_autopay': return `${next.enabled === true ? 'mengaktifkan' : 'menghentikan'} pembayaran otomatis untuk ${subscription}`
    case 'customer_consented_autopay': return `mencatat persetujuan pelanggan untuk pembayaran otomatis ${subscription}`
    case 'autopay_outside_consent': return `tidak mendebit invoice${quoted(text(next.invoice_number))} karena jumlahnya di luar batas persetujuan autopay`
    case 'queue_invoice_email': return `mengirim email invoice${quoted(text(next.number))}`
    case 'retry_customer_email': return 'mencoba lagi pengiriman email ke pelanggan'
    case 'update_email_reminders': return `${next.enabled === true ? 'mengaktifkan' : 'menonaktifkan'} email pengingat pelanggan`
    case 'customer_unsubscribed_reminders': return 'mencatat pelanggan berhenti menerima email pengingat'
    case 'remove_email_suppression': return `mengizinkan lagi email ke${quoted(text(prev.email) || text(next.email))}`
    case 'update_business_logo': return 'mengganti logo bisnis'
    case 'remove_business_logo': return 'menghapus logo bisnis'
    case 'resume_platform_auto_renew': return 'mengaktifkan lagi perpanjangan otomatis langganan PayLanggan'
    case 'cancel_platform_auto_renew': return 'menghentikan perpanjangan otomatis langganan PayLanggan'
    case 'reconsent_platform_auto_renew': return `menyetujui harga baru langganan PayLanggan${typeof next.consented_amount === 'number' ? ` ${rupiah(next.consented_amount)}` : ''} untuk didebit otomatis`
    case 'platform_trial_started': return 'mencatat masa coba PayLanggan dimulai'
    case 'platform_trial_ended': return 'mencatat masa coba PayLanggan berakhir dan tagihan pertama terbit'
    case 'platform_account_inactive': return 'mencatat akun PayLanggan tidak aktif karena tagihan belum dibayar'
    case 'void_platform_invoice': return `membatalkan tagihan PayLanggan${typeof prev.amount === 'number' ? ` ${rupiah(prev.amount)}` : ''} yang tidak dibayar`
    default: return `melakukan aksi ${entry.action.replaceAll('_', ' ')}`
  }
}

const relative = new Intl.RelativeTimeFormat('id-ID', { numeric: 'auto' })
// numeric: 'auto' turns -2 days into "kemarin dulu"; plain numbers read clearer past yesterday.
const relativeNumeric = new Intl.RelativeTimeFormat('id-ID', { numeric: 'always' })

/** Local calendar day as a day number, so differences ignore the time of day and DST. */
function calendarDay(date: Date) {
  return Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()) / 86400000
}

/** "baru saja", "5 menit lalu", "kemarin", "3 hari lalu"; older than a month falls back to the date. */
export function relativeTime(value: string, now = new Date()) {
  const seconds = Math.round((new Date(value).getTime() - now.getTime()) / 1000)
  const abs = Math.abs(seconds)
  if (abs < 45) return 'baru saja'
  if (abs < 3600) return relative.format(Math.round(seconds / 60), 'minute')
  if (abs < 12 * 3600) return relative.format(Math.round(seconds / 3600), 'hour')
  // Count calendar days, not 24-hour blocks: 23:00 two days ago is "2 hari lalu", not "kemarin",
  // so the label agrees with the dayHeading group the entry sits under.
  const days = calendarDay(new Date(value)) - calendarDay(now)
  if (days === 0) return relative.format(Math.round(seconds / 3600), 'hour')
  if (Math.abs(days) < 30) return Math.abs(days) === 1 ? relative.format(days, 'day') : relativeNumeric.format(days, 'day')
  return new Date(value).toLocaleDateString('id-ID', { dateStyle: 'medium' })
}

export function absoluteTime(value: string) {
  return new Date(value).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
}

/** Heading for the day group an entry falls in: "Hari ini", "Kemarin", or a date. */
export function dayHeading(value: string, now = new Date()) {
  const day = new Date(value)
  const key = (date: Date) => `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`
  const yesterday = new Date(now)
  yesterday.setDate(now.getDate() - 1)
  if (key(day) === key(now)) return 'Hari ini'
  if (key(day) === key(yesterday)) return 'Kemarin'
  return day.toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })
}
