import { useEffect, useState, type FormEvent } from 'react'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import { useConfirmAction } from '../../hooks/useConfirmAction'
import { Check, Copy, KeyRound, Plus, RotateCw, ShieldCheck, Trash2 } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import KpiCard from '../../components/dashboard/KpiCard'
import EmptyState from '../../components/ui/EmptyState'
import ErrorMessage, { SuccessMessage } from '../../components/ui/ErrorMessage'
import GlassPanel from '../../components/ui/GlassPanel'
import Tabs from '../../components/ui/Tabs'
import Input from '../../components/ui/Input'
import Modal from '../../components/ui/Modal'
import StatusStamp from '../../components/ui/StatusStamp'
import SubmitButton from '../../components/ui/SubmitButton'
import { useAuth } from '../../context/AuthContext'
import EmbedSitesPanel from './EmbedSitesPanel'
import {
  ApiError,
  createIntegrationKey,
  listIntegrationKeys,
  revokeIntegrationKey,
  type CreatedIntegrationKey,
  type IntegrationKey,
} from '../../lib/api'

// API credentials remain in the codebase but are temporarily hidden from the dashboard.
const API_INTEGRATION_ENABLED = false
const modeTabs = [{ id: 'dropin', label: 'Via skrip drop-in' }, { id: 'api', label: 'Via API' }] as const

function formatDate(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime())
    ? 'Tanggal tidak tersedia'
    : date.toLocaleString('id-ID', { day: 'numeric', month: 'long', year: 'numeric', hour: '2-digit', minute: '2-digit' })
}

export default function IntegrationKeysPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const [keys, setKeys] = useState<IntegrationKey[]>([])
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [creating, setCreating] = useState(false)
  const [revokingId, setRevokingId] = useState<string | null>(null)
  const [createOpen, setCreateOpen] = useState(false)
  const [keyName, setKeyName] = useState('')
  const [newKey, setNewKey] = useState<CreatedIntegrationKey | null>(null)
  const [copied, setCopied] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [mode, setMode] = useState<'dropin' | 'api'>('dropin')

  useEffect(() => {
    if (!token) return
    let active = true
    listIntegrationKeys(token)
      .then((result) => { if (active) setKeys(result) })
      .catch((err) => { if (active) setError(err instanceof ApiError ? err.message : 'Gagal memuat kunci integrasi.') })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [token])

  async function refresh() {
    if (!token) return
    setRefreshing(true)
    setError(null)
    try {
      setKeys(await listIntegrationKeys(token))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal memperbarui daftar kunci.')
    } finally {
      setRefreshing(false)
    }
  }

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!token || creating) return
    const name = keyName.trim()
    if (!name) {
      setError('Nama kunci wajib diisi.')
      return
    }
    setCreating(true)
    setError(null)
    setNotice(null)
    try {
      const created = await createIntegrationKey(token, name)
      const keyInfo: IntegrationKey = {
        id: created.id,
        name: created.name,
        created_at: created.created_at,
        revoked_at: created.revoked_at,
      }
      setKeys((current) => [keyInfo, ...current])
      setNewKey(created)
      setCopied(false)
      setKeyName('')
      setCreateOpen(false)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal membuat kunci integrasi.')
    } finally {
      setCreating(false)
    }
  }

  async function copySecret() {
    if (!newKey) return
    try {
      await navigator.clipboard.writeText(newKey.secret_key)
      setCopied(true)
      setError(null)
    } catch {
      setError('Gagal menyalin otomatis. Pilih dan salin kunci secara manual.')
    }
  }

  const revokeConfirm = useConfirmAction<IntegrationKey>()

  function revoke(key: IntegrationKey) {
    if (revokingId !== null) return
    revokeConfirm.ask(key)
  }

  async function confirmRevoke() {
    const key = revokeConfirm.target
    if (!key) return
    revokeConfirm.close()
    await revokeNow(key)
  }

  async function revokeNow(key: IntegrationKey) {
    if (!token || revokingId !== null) return
    setRevokingId(key.id)
    setError(null)
    setNotice(null)
    try {
      await revokeIntegrationKey(token, key.id)
      if (newKey?.id === key.id) setNewKey(null)
      setKeys((current) => current.map((item) => item.id === key.id
        ? { ...item, revoked_at: new Date().toISOString() }
        : item))
      setNotice(`Kunci "${key.name}" berhasil dicabut.`)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal mencabut kunci integrasi.')
    } finally {
      setRevokingId(null)
    }
  }

  const activeKeys = keys.filter((key) => !key.revoked_at)

  return (
    <div className="integration-page w-full min-w-0">
      <DashboardPageHeader
        title="Integrasi Website"
        description="Pasang skrip checkout PayLanggan pada website Anda."
      />

      {API_INTEGRATION_ENABLED && <Tabs variant="segmented" className="mb-6" label="Cara integrasi" items={modeTabs} value={mode} onChange={setMode} />}
      <div className="mb-6">
          {mode === 'dropin' ? <EmbedSitesPanel /> : (
            <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
              <div>
                <h3 className="font-display text-[16px] font-bold text-ink">Integrasi melalui server</h3>
                <p className="mt-2 text-[13px] leading-relaxed text-body">Buat pesanan dan periksa status pembayaran dari server website Anda. Simpan secret key hanya di server.</p>
              </div>
              <div className="doc-line rounded-xl border bg-canvas p-4 text-[13px] text-body dark:bg-white/5">
                <p className="font-semibold text-ink">Langkah singkat</p>
                <ol className="mt-2 list-inside list-decimal space-y-1">
                  <li>Buat kunci integrasi di bawah.</li>
                  <li>Simpan kunci pada server website bisnis.</li>
                  <li>Gunakan API PayLanggan untuk membuat pesanan dan membaca statusnya.</li>
                </ol>
                <p className="mt-3 text-[12px] text-muted">Gunakan endpoint API integrasi yang didokumentasikan bersama proyek.</p>
              </div>
            </div>
          )}
      </div>

      {mode === 'api' && <>

      <div className="mb-6 grid gap-4 sm:grid-cols-2">
        <KpiCard label="Kunci aktif" value={activeKeys.length} caption="Kunci berlaku sampai Anda mencabutnya." />
        <GlassPanel className="flex items-start gap-4">
          <span className="rounded-xl bg-emerald-100 p-3 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300"><ShieldCheck size={22} /></span>
          <div>
            <p className="text-[14px] font-semibold text-ink">Simpan kunci di server bisnis</p>
            <p className="mt-1 text-[13px] leading-relaxed text-body">Kunci ini digunakan oleh server website untuk membuat dan memeriksa pesanan. Jangan masukkan ke kode browser.</p>
          </div>
        </GlassPanel>
      </div>

      <ErrorMessage message={error} className="mb-4" />
      <SuccessMessage message={notice} className="mb-4" />

      {newKey && (
        <section aria-labelledby="new-key-title" className="mb-6 rounded-2xl border border-amber-300 bg-amber-50 p-5 shadow-sm sm:p-6">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div>
              <h2 id="new-key-title" className="font-display text-[17px] font-bold text-ink">Kunci baru: {newKey.name}</h2>
              <p className="mt-1 text-[13px] leading-relaxed text-amber-900">Salin dan simpan sekarang. Kunci rahasia ini tidak akan ditampilkan lagi setelah panel ditutup atau halaman dimuat ulang.</p>
            </div>
            <span className="rounded-[8px] bg-amber-100 px-3 py-1 text-[11px] font-semibold text-amber-900">Ditampilkan sekali</span>
          </div>
          <label htmlFor="integration-secret" className="mt-5 block text-[12px] font-semibold text-ink">Secret key</label>
          <div className="mt-2 flex flex-col gap-2 sm:flex-row">
            <input id="integration-secret" readOnly value={newKey.secret_key} onFocus={(event) => event.currentTarget.select()}
              className="min-w-0 flex-1 rounded-xl border border-amber-300 bg-white px-4 py-2.5 font-mono text-[13px] text-ink" />
            <SubmitButton type="button" onClick={copySecret} className="justify-center gap-2">
              {copied ? <Check size={16} /> : <Copy size={16} />}
              {copied ? 'Tersalin' : 'Salin kunci'}
            </SubmitButton>
          </div>
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
            <p className="text-[12px] text-amber-900">Simpan sebagai <code className="font-semibold">PAYLANGGAN_SECRET_KEY</code> di server website bisnis.</p>
            <button type="button" onClick={() => { setNewKey(null); setCopied(false) }}
              className="rounded-lg border border-amber-500 px-3 py-2 text-[12px] font-semibold text-amber-950 hover:bg-amber-100">
              Saya sudah menyimpan kunci
            </button>
          </div>
        </section>
      )}

      <GlassPanel>
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="font-display text-[18px] font-bold text-ink">Kunci integrasi</h2>
            <p className="mt-1 text-[13px] text-body">Gunakan nama yang menunjukkan website atau sistem pemakainya.</p>
          </div>
          <div className="flex gap-2">
            <SubmitButton type="button" variant="secondary" onClick={refresh} disabled={refreshing || loading}>
              <RotateCw size={16} aria-hidden="true" className={refreshing ? 'animate-spin' : ''} /> Perbarui
            </SubmitButton>
            <SubmitButton write type="button" disabled={Boolean(newKey)} onClick={() => { setError(null); setCreateOpen(true) }}>
              <Plus size={16} aria-hidden="true" /> Buat kunci
            </SubmitButton>
          </div>
        </div>

        {loading ? (
          <p role="status" className="mt-8 text-[13px] text-muted">Memuat kunci integrasi...</p>
        ) : keys.length === 0 ? (
          <EmptyState card={false} className="mt-4" icon={KeyRound} title="Belum ada kunci integrasi" description="Buat kunci pertama untuk menghubungkan server website bisnis." />
        ) : (
          <div className="mt-6 space-y-3">
            {keys.map((key) => (
              <div key={key.id} className="flex flex-col gap-4 rounded-xl border border-white/60 bg-paper p-4 sm:flex-row sm:items-center sm:justify-between">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <p className="font-semibold text-ink">{key.name}</p>
                    <StatusStamp tone={key.revoked_at ? 'muted' : 'paid'}>{key.revoked_at ? 'Dicabut' : 'Aktif'}</StatusStamp>
                  </div>
                  <p className="mt-1 text-[12px] text-muted">Dibuat {formatDate(key.created_at)}{key.revoked_at ? ` · Dicabut ${formatDate(key.revoked_at)}` : ''}</p>
                </div>
                {!key.revoked_at && (
                  <SubmitButton write type="button" variant="dangerOutline" disabled={revokingId !== null} onClick={() => revoke(key)}><Trash2 size={14} aria-hidden="true" /> {revokingId === key.id ? 'Mencabut...' : 'Cabut kunci'}</SubmitButton>
                )}
              </div>
            ))}
          </div>
        )}
      </GlassPanel>

      </>}

      <Modal open={createOpen} onClose={() => { if (!creating) setCreateOpen(false) }} title="Buat kunci integrasi">
        <form onSubmit={create} className="space-y-5">
          <p className="text-[13px] leading-relaxed text-body">Beri nama sesuai website atau aplikasi yang akan menggunakan kunci ini. Secret key akan ditampilkan satu kali setelah dibuat.</p>
          <Input id="integration-name" label="Nama kunci" value={keyName} onChange={(event) => setKeyName(event.target.value)}
            placeholder="Website Kelana Workspace" maxLength={100} required autoFocus />
          <ErrorMessage message={error} />
          <div className="flex justify-end gap-2">
            <button type="button" disabled={creating} onClick={() => setCreateOpen(false)}
              className="rounded-xl border border-white/70 px-4 py-2 text-[13px] font-semibold text-body hover:bg-canvas">Batal</button>
            <SubmitButton type="submit" disabled={creating} className="px-4 py-2 text-[13px]">
              {creating ? 'Membuat...' : 'Buat kunci'}
            </SubmitButton>
          </div>
        </form>
      </Modal>
      <ConfirmDialog
        open={revokeConfirm.open}
        onClose={revokeConfirm.close}
        onConfirm={() => { void confirmRevoke() }}
        title="Cabut kunci API?"
        description={<>Kunci <strong className="text-ink">{revokeConfirm.target?.name}</strong> akan langsung berhenti berlaku. Website atau sistem yang masih memakai kunci ini tidak bisa lagi membuat atau membaca pesanan sampai diganti dengan kunci baru. Tindakan ini tidak bisa dibatalkan.</>}
        confirmLabel="Cabut kunci"
      />
    </div>
  )
}
