import type { ReactNode } from 'react'
import type { PlatformPlan, PlatformSubscription } from '../../lib/api'
import { formatCurrency } from '../../lib/format'
import { renewalState, shortDate } from '../../lib/platformRenewal'
import { platformStatusLabel, scheduledPriceNote } from '../../lib/platformAccess'
import GlassPanel from '../ui/GlassPanel'
import StatusStamp, { type StampTone } from '../ui/StatusStamp'
import { billingDate } from './format'
import SubmitButton from '../ui/SubmitButton'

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
        : platformStatusLabel(subscription.status)
  const priceNote = scheduledPriceNote(plan)
  return (
    <GlassPanel className="min-w-0">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h3 className="text-base font-semibold text-ink">{plan?.name ?? 'PayLanggan Bulanan'}</h3>
        <StatusStamp tone={tone}>{label}</StatusStamp>
      </div>
      <p className="mt-4 text-3xl font-bold text-ink">{plan ? formatCurrency(plan.amount) : '—'} <span className="text-sm font-normal text-body">/ bulan</span></p>
      {cancelled && subscription?.paid_through && (
        <p className="mt-3 text-sm font-medium text-ink">{state === 'ended' ? 'Berakhir' : 'Berakhir pada'} {shortDate(subscription.paid_through)}</p>
      )}
      {priceNote && <p className="mt-3 text-sm text-body">{priceNote}</p>}
      <dl className="mt-6 grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] gap-x-4 gap-y-4 text-sm">
        {!cancelled && subscription?.paid_through && <><dt className="text-body">Berlaku sampai</dt><dd className="font-medium text-ink">{paidThrough}</dd></>}
        {!cancelled && subscription?.next_billing_date && <><dt className="text-body">{state === 'renewing' ? 'Penagihan berikutnya' : 'Periode tagihan berikutnya'}</dt><dd className="font-medium text-ink">{nextBilling}</dd></>}
        {subscription?.status === 'trialing' && subscription.trial_ends_at && <><dt className="text-body">Masa coba berakhir</dt><dd className="font-medium text-ink">{billingDate(subscription.trial_ends_at)}</dd></>}
        {subscription?.status === 'past_due' && subscription.grace_ends_at && <><dt className="text-body">Tidak aktif mulai</dt><dd className="font-medium text-ink">{billingDate(subscription.grace_ends_at)}</dd></>}
        {subscription?.status === 'inactive' && subscription.inactive_at && <><dt className="text-body">Tidak aktif sejak</dt><dd className="font-medium text-ink">{billingDate(subscription.inactive_at)}</dd></>}
        <dt className="text-body">Pembayaran otomatis</dt>
        <dd><StatusStamp tone={subscription?.auto_renew ? 'paid' : 'muted'}>{subscription?.auto_renew ? 'Aktif' : cancelled ? 'Dihentikan' : 'Belum aktif'}</StatusStamp></dd>
      </dl>
      {state === 'not_renewing' && (subscription?.can_resume_renewal
        ? <p className="mt-4 text-sm text-body">Langganan tetap aktif sampai tanggal berakhir. Aktifkan lagi perpanjangan otomatis agar kartu Anda ditagih setiap bulan.</p>
        : <p className="mt-4 text-sm text-body">Kartu untuk pembayaran otomatis tidak tersimpan, jadi perpanjangan otomatis belum bisa diaktifkan lagi. Lakukan pembayaran baru setelah periode berakhir.</p>)}
      {state === 'ended' && <p className="mt-4 text-sm text-body">Periode langganan sudah berakhir. Lakukan pembayaran baru untuk berlangganan lagi.</p>}
      {subscription?.status === 'trialing' && <p className="mt-4 text-sm text-body">Semua fitur terbuka selama masa coba. Bayar kapan saja; periode berbayar pertama dimulai saat masa coba berakhir, jadi sisa hari coba tidak hilang.</p>}
      {subscription?.status === 'past_due' && <p className="mt-4 text-sm text-body">Tagihan belum dibayar. Akun tetap bisa dipakai penuh sampai tanggal di atas, lalu menjadi tidak aktif dan hanya bisa dilihat.</p>}
      {subscription?.status === 'inactive' && <p className="mt-4 text-sm text-body">Akun tidak aktif: data hanya bisa dilihat, perpanjangan langganan pelanggan dan pesanan baru dihentikan. Invoice yang sudah terbit tetap bisa dibayar pelanggan. Setelah Anda membayar, hanya periode langganan pelanggan yang sedang berjalan yang ditagih.</p>}
      {state === 'none' && !subscription?.auto_renew && subscription?.status !== 'trialing' && subscription?.status !== 'inactive' && <p className="mt-4 text-sm text-body">Pembayaran otomatis belum aktif</p>}
      {children}
      {state === 'not_renewing' && subscription?.can_resume_renewal && <SubmitButton type="button" disabled={busy} onClick={onResumeRenewal} className="mt-6">Aktifkan lagi</SubmitButton>}
      {subscription?.auto_renew && <SubmitButton type="button" variant="dangerOutline" disabled={busy} onClick={onCancel} className="mt-6">Hentikan perpanjangan otomatis</SubmitButton>}
    </GlassPanel>
  )
}
