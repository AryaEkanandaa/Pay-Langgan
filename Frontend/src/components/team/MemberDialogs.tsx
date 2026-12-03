import { useEffect, useState } from 'react'
import { deactivateUser, updateUserRole, type TeamRole, type UserDTO } from '../../lib/api'
import { useConfirmAction } from '../../hooks/useConfirmAction'
import ConfirmDialog from '../ui/ConfirmDialog'
import Modal from '../ui/Modal'
import Select from '../ui/Select'
import SubmitButton from '../ui/SubmitButton'
import type { MemberAction } from './MemberMenu'

export const roleLabels: Record<UserDTO['role'], string> = { super_admin: 'Super Admin', admin: 'Admin', sales: 'Sales', finance: 'Finance' }

const roleHints: Record<TeamRole, string> = {
  admin: 'Mengelola seluruh bisnis, termasuk tim, integrasi, dan langganan PayLanggan.',
  sales: 'Mengelola pelanggan dan langganan.',
  finance: 'Mengelola invoice dan pembayaran.',
}

export interface MemberRequest { member: UserDTO; action: MemberAction }

interface MemberDialogsProps {
  token: string
  request: MemberRequest | null
  onClose: () => void
  onChanged: (member: UserDTO, message: string) => void
}

/** The change-role modal and the revoke-access confirmation for one member. */
export default function MemberDialogs({ token, request, onClose, onChanged }: MemberDialogsProps) {
  const member = request?.member ?? null
  const [role, setRole] = useState<TeamRole>('sales')
  const [saving, setSaving] = useState(false)
  const [roleError, setRoleError] = useState<string | null>(null)
  const revoke = useConfirmAction<UserDTO>()
  const { ask: askRevoke } = revoke

  useEffect(() => {
    if (!request) return
    if (request.action === 'role') {
      setRole(request.member.role === 'super_admin' ? 'admin' : request.member.role)
      setRoleError(null)
    } else {
      askRevoke(request.member)
    }
    // Opening a dialog is driven by the request only.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [request])

  async function saveRole() {
    if (!member || saving) return
    setSaving(true)
    setRoleError(null)
    try {
      const updated = await updateUserRole(token, member.id, role)
      onChanged(updated, `Peran ${updated.name} diubah menjadi ${roleLabels[updated.role]}. ${updated.name} perlu masuk kembali.`)
      onClose()
    } catch (err) {
      setRoleError(err instanceof Error && err.message ? err.message : 'Peran anggota belum dapat diubah.')
    } finally {
      setSaving(false)
    }
  }

  const roleOpen = request?.action === 'role'
  return <>
    <Modal open={roleOpen} onClose={() => { if (!saving) onClose() }} title="Ubah peran" trapFocus>
      {member && <div className="space-y-5">
        <p className="text-[14px] leading-6 text-body">Pilih peran baru untuk <span className="font-semibold text-ink">{member.name}</span> ({member.email}). Setelah peran diubah, {member.name} akan keluar dari semua perangkat dan perlu masuk kembali.</p>
        <div>
          <Select id="member-role" label="Peran" value={role} disabled={saving} onChange={event => setRole(event.target.value as TeamRole)}>
            <option value="admin">Admin</option>
            <option value="sales">Sales</option>
            <option value="finance">Finance</option>
          </Select>
          <p className="mt-2 text-[13px] leading-5 text-body">{roleHints[role]}</p>
        </div>
        {roleError && <p role="alert" className="text-[13px] text-void dark:text-red-300">{roleError}</p>}
        <div className="flex flex-wrap justify-end gap-3">
          <button type="button" disabled={saving} onClick={onClose} className="doc-line h-10 rounded-[8px] border px-4 text-[14px] font-semibold text-ink transition-colors hover:bg-canvas focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand disabled:opacity-50">Kembali</button>
          <SubmitButton type="button" disabled={saving || role === member.role} onClick={saveRole}>{saving ? 'Menyimpan...' : 'Simpan peran'}</SubmitButton>
        </div>
      </div>}
    </Modal>
    <ConfirmDialog
      open={revoke.open}
      onClose={() => { revoke.close(); if (!revoke.busy) onClose() }}
      onConfirm={() => revoke.run(async target => {
        const updated = await deactivateUser(token, target.id)
        onChanged(updated, `Akses ${updated.name} telah dicabut.`)
        onClose()
      }, 'Akses anggota belum dapat dicabut.')}
      title="Cabut akses anggota"
      tone="danger"
      confirmLabel="Cabut akses"
      busy={revoke.busy}
      error={revoke.error}
      description={revoke.target && <>
        <p><span className="font-semibold text-ink">{revoke.target.name}</span> ({revoke.target.email}) akan langsung keluar dari semua perangkat dan tidak dapat masuk lagi ke bisnis ini.</p>
        <p className="mt-2">Data yang pernah dibuat atau diubahnya tetap tersimpan dan tercatat atas namanya. Tindakan ini tidak dapat dibatalkan dari dasbor.</p>
      </>}
    />
  </>
}
