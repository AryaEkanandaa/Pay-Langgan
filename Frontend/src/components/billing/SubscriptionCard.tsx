import type { ReactNode } from 'react'
import type { PlatformPlan, PlatformSubscription } from '../../lib/api'
import { formatCurrency } from '../../lib/format'
import { renewalState, shortDate } from '../../lib/platformRenewal'
import GlassPanel from '../ui/GlassPanel'
import StatusStamp, { type StampTone } from '../ui/StatusStamp'
import { billingDate } from './format'

const statuses: Record<Exclude<PlatformSubscription['status'], 'cancelled'>, [string, StampTone]> = {
  not_subscribed: ['Belum berlangganan', 'muted'], pending: ['Menunggu pembayaran', 'waiting'], active: ['Aktif', 'paid'],
  past_due: ['Pembayaran belum selesai', 'waiting'],
}

interface SubscriptionCardProps {
  plan: PlatformPlan | null
  subscription: PlatformSubscription | null
  busy: boolean
  onCancel: () => void
  onResumeRenewal: () => void
  children?: ReactNode
}

export default function SubscriptionCard({ plan, subscription, busy, onCancel, onResumeRenewal, children }: SubscriptionCardProps) {
  const state = renewalState(subscription)
  const paidThrough = billingDate(subscription?.paid_through)
  const nextBilling = billingDate(subscription?.next_billing_date)
  const cancelled = subscription?.status === 'cancelled'
  const [label, tone]: [string, StampTone] = !subscription ? ['—', 'muted']
    : state === 'not_renewing' ? ['Tidak diperpanjang', 'waiting']
      : state === 'ended' ? ['Berakhir', 'muted']
        : statuses[subscription.status as keyof typeof statuses]
  return (
    <GlassPanel className="min-w-0">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h3 className="text-base font-semibold text-ink">{plan?.name ?? 'PayLanggan Bulanan'}</h3>
        <StatusStamp tone={tone}>{label}</StatusStamp>
      </div>
      <p className="mt-4 text-3xl font-bold text-ink">{formatCurrency(plan?.amount ?? 300000)} <span className="text-sm font-normal text-body">/ bulan</span></p>
      {cancelled && subscription?.paid_through && (
        <p className="mt-3 text-sm font-medium text-ink">{state === 'ended' ? 'Berakhir' : 'Berakhir pada'} {shortDate(subscription.paid_through)}</p>
      )}
      <dl className="mt-6 grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] gap-x-4 gap-y-4 text-sm">
        {!cancelled && subscription?.paid_through && <><dt className="text-body">Berlaku sampai</dt><dd className="font-medium text-ink">{paidThrough}</dd></>}
        {!cancelled && subscription?.next_billing_date && <><dt className="text-body">{state === 'renewing' ? 'Penagihan berikutnya' : 'Periode tagihan berikutnya'}</dt><dd className="font-medium text-ink">{nextBilling}</dd></>}
        <dt className="text-body">Pembayaran otomatis</dt>
        <dd><StatusStamp tone={subscription?.auto_renew ? 'paid' : 'muted'}>{subscription?.auto_renew ? 'Aktif' : cancelled ? 'Dihentikan' : 'Belum aktif'}</StatusStamp></dd>
      </dl>
      {state === 'not_renewing' && (subscription?.can_resume_renewal
        ? <p className="mt-4 text-sm text-body">Langganan tetap aktif sampai tanggal berakhir. Aktifkan lagi perpanjangan otomatis agar kartu Anda ditagih setiap bulan.</p>
        : <p className="mt-4 text-sm text-body">Kartu untuk pembayaran otomatis tidak tersimpan, jadi perpanjangan otomatis belum bisa diaktifkan lagi. Lakukan pembayaran baru setelah periode berakhir.</p>)}
      {state === 'ended' && <p className="mt-4 text-sm text-body">Periode langganan sudah berakhir. Lakukan pembayaran baru untuk berlangganan lagi.</p>}
      {state === 'none' && !subscription?.auto_renew && <p className="mt-4 text-sm text-body">Pembayaran otomatis belum aktif</p>}
      {children}
      {state === 'not_renewing' && subscription?.can_resume_renewal && <button type="button" disabled={busy} onClick={onResumeRenewal} className="mt-6 h-10 rounded-[8px] bg-blue-700 px-5 text-sm font-semibold text-white focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand disabled:opacity-50">Aktifkan lagi</button>}
      {subscription?.auto_renew && <button type="button" disabled={busy} onClick={onCancel} className="mt-6 rounded-[8px] border border-red-300 px-4 py-3 text-sm font-semibold text-red-700 focus-visible:outline focus-visible:outline-2 focus-visible:outline-red-600 disabled:opacity-50 dark:border-red-800 dark:text-red-300">Hentikan perpanjangan otomatis</button>}
    </GlassPanel>
  )
}
