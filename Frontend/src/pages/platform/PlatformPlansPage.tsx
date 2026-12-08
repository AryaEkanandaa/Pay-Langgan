import { useCallback, useEffect, useState, type FormEvent } from 'react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import GlassPanel from '../../components/ui/GlassPanel'
import DataTable, { tableCell as cell, tableRow as row } from '../../components/ui/DataTable'
import ErrorMessage, { NoticeMessage, SuccessMessage } from '../../components/ui/ErrorMessage'
import Input from '../../components/ui/Input'
import Modal from '../../components/ui/Modal'
import StatusStamp from '../../components/ui/StatusStamp'
import SubmitButton from '../../components/ui/SubmitButton'
import Switch from '../../components/ui/Switch'
import Textarea from '../../components/ui/Textarea'
import TextButton from '../../components/ui/TextButton'
import CatalogViewSwitch from '../dashboard/catalog/CatalogViewSwitch'
import { useAuth } from '../../context/AuthContext'
import { ApiError, listAdminPlatformPlans, updateAdminPlatformPlan, type AdminPlatformPlan } from '../../lib/api'
import type { CatalogView } from '../../lib/catalogTable'
import { formatCurrency } from '../../lib/format'
import { scheduledPriceDate } from '../../lib/platformAccess'
import { parseRupiah, planBusinessCount, planForm, planInput, priceChange, type PlanForm } from '../../lib/platformPlans'

const VIEW_KEY = 'paylanggan_platform_plans_view'

function longDate(value: string | Date) {
  return new Date(value).toLocaleDateString('id-ID', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'Asia/Jakarta' })
}

function PriceNote({ plan }: { plan: AdminPlatformPlan }) {
  if (plan.pending_price == null || !plan.pending_price_effective_at) return null
  return <p className="text-[13px] text-body">Menjadi {formatCurrency(plan.pending_price)} mulai {longDate(plan.pending_price_effective_at)}</p>
}

const counts: Array<[keyof AdminPlatformPlan['businesses'], string]> = [
  ['trialing', 'Masa coba'], ['active', 'Aktif'], ['past_due', 'Masa tenggang'], ['inactive', 'Tidak aktif'], ['cancelled', 'Berhenti'],
]

/** The PayLanggan plans businesses pay for, edited by a Super Admin. */
export default function PlatformPlansPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const [plans, setPlans] = useState<AdminPlatformPlan[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [editing, setEditing] = useState<AdminPlatformPlan | null>(null)
  const [view, setView] = useState<CatalogView>(() => (localStorage.getItem(VIEW_KEY) === 'tabel' ? 'tabel' : 'kartu'))

  const load = useCallback(async (signal?: AbortSignal) => {
    if (!token) return
    try {
      setPlans(await listAdminPlatformPlans(token, signal))
      setError(null)
    } catch (err) {
      if (signal?.aborted) return
      setError(err instanceof ApiError ? err.message : 'Paket platform gagal dimuat.')
    }
  }, [token])
  useEffect(() => {
    const controller = new AbortController()
    void load(controller.signal)
    return () => controller.abort()
  }, [load])

  function changeView(next: CatalogView) {
    setView(next)
    localStorage.setItem(VIEW_KEY, next)
  }

  if (!token) return null
  return (
    <div>
      <DashboardPageHeader
        title="Paket platform"
        description="Harga yang dibayar bisnis untuk memakai PayLanggan. Perubahan harga berlaku 30 hari setelah disimpan, dan admin setiap bisnis di paket itu mendapat email."
        actions={<CatalogViewSwitch value={view} onChange={changeView} label="Tampilan paket" />}
      />
      <ErrorMessage message={error} className="mb-4" />
      {notice && <SuccessMessage message={notice} className="mb-4" />}

      {view === 'kartu' ? (
        plans === null ? <p className="text-body">Memuat paket...</p> : (
          <div className="grid gap-6 lg:grid-cols-2">
            {plans.map((plan) => (
              <GlassPanel key={plan.id} className="flex flex-col rounded-[12px]">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <h2 className="text-[17px] font-semibold text-ink">{plan.name}</h2>
                  <div className="flex flex-wrap gap-2">
                    {plan.is_default && <StatusStamp tone="info">Bawaan</StatusStamp>}
                    <StatusStamp tone={plan.active ? 'paid' : 'muted'}>{plan.active ? 'Aktif' : 'Nonaktif'}</StatusStamp>
                  </div>
                </div>
                <p className="mt-4 text-3xl font-bold text-ink">{formatCurrency(plan.monthly_price)} <span className="text-sm font-normal text-body">/ bulan</span></p>
                <div className="mt-1"><PriceNote plan={plan} /></div>
                <p className="mt-3 text-[14px] text-body">Masa coba {plan.trial_days > 0 ? `${plan.trial_days} hari` : 'tidak ada'} · kode <code className="font-mono text-[13px]">{plan.code}</code></p>
                <dl className="mt-5 grid grid-cols-5 gap-2 text-center">
                  {counts.map(([key, label]) => (
                    <div key={key} className="doc-line rounded-[8px] border px-1 py-2">
                      <dd className="text-[18px] font-semibold text-ink">{plan.businesses[key]}</dd>
                      <dt className="mt-0.5 text-[11px] leading-tight text-body">{label}</dt>
                    </div>
                  ))}
                </dl>
                {plan.landing_features.length > 0 && (
                  <ul className="mt-5 list-disc space-y-1 pl-5 text-[14px] text-body">
                    {plan.landing_features.map((feature) => <li key={feature}>{feature}</li>)}
                  </ul>
                )}
                <div className="mt-auto flex justify-end pt-5">
                  <SubmitButton type="button" variant="secondary" onClick={() => { setNotice(null); setEditing(plan) }}>Ubah paket</SubmitButton>
                </div>
              </GlassPanel>
            ))}
          </div>
        )
      ) : (
        <DataTable loading={plans === null} rowCount={plans?.length ?? 0} empty="Belum ada paket." columns={[
          { label: 'Paket' }, { label: 'Harga / bulan', align: 'right' }, { label: 'Lama masa coba' }, { label: 'Status' },
          ...counts.map(([, label]) => ({ label, align: 'right' as const })), { label: 'Aksi', hidden: true },
        ]}>
          {(plans ?? []).map((plan) => (
            <tr key={plan.id} className={row}>
              <td className={`${cell} font-medium text-ink`}>{plan.name}{plan.is_default && <span className="ml-2 text-[12px] font-normal text-body">(bawaan)</span>}</td>
              <td className={`${cell} text-right`}><span className="font-medium text-ink">{formatCurrency(plan.monthly_price)}</span><PriceNote plan={plan} /></td>
              <td className={`${cell} text-body`}>{plan.trial_days > 0 ? `${plan.trial_days} hari` : '—'}</td>
              <td className={cell}><StatusStamp tone={plan.active ? 'paid' : 'muted'}>{plan.active ? 'Aktif' : 'Nonaktif'}</StatusStamp></td>
              {counts.map(([key]) => <td key={key} className={`${cell} text-right text-body`}>{plan.businesses[key]}</td>)}
              <td className={`${cell} text-right`}><TextButton onClick={() => { setNotice(null); setEditing(plan) }}>Ubah</TextButton></td>
            </tr>
          ))}
        </DataTable>
      )}

      <EditPlanModal
        token={token}
        plan={editing}
        onClose={() => setEditing(null)}
        onSaved={(message) => { setEditing(null); setNotice(message); void load() }}
      />
    </div>
  )
}

function EditPlanModal({ token, plan, onClose, onSaved }: { token: string; plan: AdminPlatformPlan | null; onClose: () => void; onSaved: (message: string) => void }) {
  const [form, setForm] = useState<PlanForm | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    setForm(plan ? planForm(plan) : null)
    setError(null)
  }, [plan])

  if (!plan || !form) return <Modal open={false} onClose={onClose} title="Ubah paket">{null}</Modal>

  const price = parseRupiah(form.price)
  const change = Number.isFinite(price) ? priceChange(plan, price) : 'none'
  const affected = planBusinessCount(plan)
  const set = (patch: Partial<PlanForm>) => setForm((current) => (current ? { ...current, ...patch } : current))

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!plan || !form) return
    const result = planInput(form)
    if (result.error !== null) { setError(result.error); return }
    setBusy(true)
    setError(null)
    try {
      const saved = await updateAdminPlatformPlan(token, plan.id, result.input)
      onSaved(change === 'schedule' && saved.pending_price_effective_at
        ? `Paket disimpan. Harga baru berlaku ${longDate(saved.pending_price_effective_at)}; admin bisnis di paket ini akan menerima email.`
        : change === 'cancel_schedule' ? 'Paket disimpan dan perubahan harga dibatalkan.' : 'Paket disimpan.')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Paket belum dapat disimpan.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal open onClose={() => { if (!busy) onClose() }} title={`Ubah ${plan.name}`} size="wide">
      <form onSubmit={(event) => void submit(event)} className="space-y-4">
        <Input label="Nama paket" value={form.name} onChange={(event) => set({ name: event.target.value })} required maxLength={100} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Harga per bulan (Rp)" inputMode="numeric" value={form.price} onChange={(event) => set({ price: event.target.value })} required />
          <Input label="Masa coba (hari)" type="number" min={0} max={60} value={form.trialDays} onChange={(event) => set({ trialDays: event.target.value })} required />
        </div>
        {change === 'schedule' && (
          <NoticeMessage message={`Harga baru ${formatCurrency(price)} berlaku ${longDate(scheduledPriceDate(new Date()))}. ${affected} bisnis di paket ini akan menerima email dan harus menyetujui ulang pembayaran otomatis; tagihan di atas jumlah yang disetujui tidak didebit otomatis.`} />
        )}
        {change === 'cancel_schedule' && <NoticeMessage message="Harga dikembalikan ke harga sekarang, jadi perubahan harga yang terjadwal dibatalkan." />}
        <Textarea label="Poin di landing page" hint="(satu per baris, maksimal 12)" rows={8} value={form.features} onChange={(event) => set({ features: event.target.value })} />
        <div className="flex items-center justify-between gap-4">
          <div>
            <p className="text-[14px] font-medium text-ink">Tersedia untuk pendaftaran</p>
            <p className="text-[13px] text-body">{plan.is_default ? 'Paket bawaan selalu aktif.' : 'Paket nonaktif tidak tampil di landing page.'}</p>
          </div>
          <Switch checked={form.active} onChange={(active) => set({ active })} label="Paket aktif" disabled={plan.is_default} />
        </div>
        <ErrorMessage message={error} />
        <div className="flex justify-end gap-3">
          <SubmitButton type="button" variant="secondary" onClick={onClose} disabled={busy}>Batal</SubmitButton>
          <SubmitButton type="submit" disabled={busy}>{busy ? 'Menyimpan...' : 'Simpan'}</SubmitButton>
        </div>
      </form>
    </Modal>
  )
}
