import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { UserPlus } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import AdminTable, { cell, formatDate, row } from '../../components/platform/AdminTable'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import CopyButton from '../../components/ui/CopyButton'
import Input from '../../components/ui/Input'
import Modal from '../../components/ui/Modal'
import StatusStamp from '../../components/ui/StatusStamp'
import SubmitButton from '../../components/ui/SubmitButton'
import { useAuth } from '../../context/AuthContext'
import { useConfirmAction } from '../../hooks/useConfirmAction'
import { ApiError, createSuperAdmin, deactivateSuperAdmin, listAdminTeam, type AdminTeamMember } from '../../lib/api'

/** The people who run PayLanggan itself. */
export default function PlatformTeamPage() {
  const { auth } = useAuth()
  const token = auth?.token
  const selfID = auth?.user.id
  const [members, setMembers] = useState<AdminTeamMember[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [adding, setAdding] = useState(false)
  const deactivate = useConfirmAction<AdminTeamMember>()

  const load = useCallback(async () => {
    if (!token) return
    try {
      setMembers(await listAdminTeam(token))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Tim platform gagal dimuat.')
    }
  }, [token])
  useEffect(() => { void load() }, [load])
  if (!token) return null

  const activeCount = (members ?? []).filter((member) => !member.deactivated_at).length

  return (
    <div>
      <div className="mb-8 flex flex-wrap items-start justify-between gap-4">
        <DashboardPageHeader title="Tim platform" description="Akun super admin yang bisa membuka konsol ini. Setiap perubahan tercatat di Aktivitas platform." className="mb-0" />
        <button type="button" onClick={() => setAdding(true)} className="inline-flex h-10 items-center gap-2 rounded-[8px] bg-brand px-4 text-[13px] font-semibold text-white hover:opacity-90">
          <UserPlus size={16} /> Tambah super admin
        </button>
      </div>
      {error && <p role="alert" className="mb-4 text-[13px] text-red-600">{error}</p>}

      <AdminTable loading={members === null} rowCount={members?.length ?? 0} empty="Belum ada super admin." columns={[{ label: 'Nama' }, { label: 'Email' }, { label: 'Ditambahkan' }, { label: 'Status' }, { label: '' }]}>
        {(members ?? []).map((member) => {
          const isSelf = member.id === selfID
          const lastActive = !member.deactivated_at && activeCount <= 1
          return (
            <tr key={member.id} className={row}>
              <td className={`${cell} font-medium text-ink`}>{member.name}{isSelf && <span className="ml-2 text-[12px] font-normal text-body">(Anda)</span>}</td>
              <td className={`${cell} text-body`}>{member.email}</td>
              <td className={`${cell} text-body`}>{formatDate(member.created_at)}</td>
              <td className={cell}>{member.deactivated_at ? <StatusStamp tone="muted">Nonaktif</StatusStamp> : <StatusStamp tone="paid">Aktif</StatusStamp>}</td>
              <td className={`${cell} text-right`}>
                {!member.deactivated_at && !isSelf && !lastActive && (
                  <button type="button" onClick={() => deactivate.ask(member)} className="text-[13px] font-semibold text-void hover:underline dark:text-red-300">Nonaktifkan</button>
                )}
              </td>
            </tr>
          )
        })}
      </AdminTable>

      <AddMemberModal token={token} open={adding} onClose={() => setAdding(false)} onCreated={() => void load()} />

      <ConfirmDialog
        open={deactivate.open}
        onClose={deactivate.close}
        onConfirm={() => void deactivate.run(async (member) => { await deactivateSuperAdmin(token, member.id); await load() }, 'Super admin belum dapat dinonaktifkan.')}
        title={`Nonaktifkan ${deactivate.target?.name ?? ''}?`}
        confirmLabel="Nonaktifkan"
        busy={deactivate.busy}
        error={deactivate.error}
        description="Orang ini langsung keluar dari semua sesi dan tidak bisa masuk lagi. Catatan aktivitasnya tetap tersimpan."
      />
    </div>
  )
}

function AddMemberModal({ token, open, onClose, onCreated }: { token: string; open: boolean; onClose: () => void; onCreated: () => void }) {
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [created, setCreated] = useState<{ email: string; password: string } | null>(null)

  useEffect(() => {
    if (open) { setName(''); setEmail(''); setError(null); setCreated(null) }
  }, [open])

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const member = await createSuperAdmin(token, name.trim(), email.trim())
      setCreated({ email: member.email, password: member.password })
      onCreated()
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Super admin belum dapat dibuat.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal open={open} onClose={() => { if (!busy) onClose() }} title={created ? 'Super admin dibuat' : 'Tambah super admin'} trapFocus>
      {created ? (
        <div className="space-y-4">
          <p className="text-[14px] leading-6 text-body">
            Berikan password awal ini kepada <strong className="text-ink">{created.email}</strong> lewat saluran yang aman. Password hanya ditampilkan sekali; minta mereka menggantinya lewat "Lupa password" setelah masuk pertama kali.
          </p>
          <div className="doc-line flex items-center justify-between gap-3 rounded-[8px] border px-4 py-3">
            <code className="font-mono text-[15px] font-semibold text-ink">{created.password}</code>
            <CopyButton text={created.password} label="Salin password" />
          </div>
          <div className="flex justify-end"><SubmitButton type="button" onClick={onClose}>Selesai</SubmitButton></div>
        </div>
      ) : (
        <form onSubmit={(event) => void submit(event)} className="space-y-4">
          <p className="text-[14px] leading-6 text-body">Super admin bisa melihat data semua bisnis, menangguhkan bisnis, dan mengubah tagihan PayLanggan.</p>
          <Input label="Nama" value={name} onChange={(event) => setName(event.target.value)} required minLength={2} maxLength={100} autoComplete="off" />
          <Input label="Email" type="email" value={email} onChange={(event) => setEmail(event.target.value)} required autoComplete="off" />
          {error && <p role="alert" className="text-[13px] text-void dark:text-red-300">{error}</p>}
          <div className="flex justify-end gap-3">
            <button type="button" onClick={onClose} disabled={busy} className="doc-line h-10 rounded-[8px] border px-4 text-[14px] font-semibold text-ink transition-colors hover:bg-canvas disabled:opacity-50 dark:hover:bg-white/10">Batal</button>
            <SubmitButton type="submit" disabled={busy}>{busy ? 'Membuat...' : 'Buat akun'}</SubmitButton>
          </div>
        </form>
      )}
    </Modal>
  )
}
