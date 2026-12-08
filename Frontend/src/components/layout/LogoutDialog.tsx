import { useState } from 'react'
import { createPortal } from 'react-dom'
import { useAuth } from '../../context/AuthContext'
import { logoutSession } from '../../lib/api'
import ConfirmDialog from '../ui/ConfirmDialog'

interface LogoutDialogProps {
  open: boolean
  onClose: () => void
}

/**
 * Asks before signing out, and offers to end the sessions on the user's
 * other devices too. Signing out of this device always clears the local
 * session, even when the server cannot be reached; signing out of every
 * device stays open with an error until the server confirms it.
 */
export default function LogoutDialog({ open, onClose }: LogoutDialogProps) {
  const { auth, logout } = useAuth()
  const [all, setAll] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  function close() {
    setAll(false)
    setError(null)
    onClose()
  }

  async function confirm() {
    if (!auth) return
    setBusy(true)
    setError(null)
    try {
      await logoutSession(auth.token, all)
    } catch {
      if (all) {
        setBusy(false)
        setError('Belum dapat keluar dari semua perangkat. Periksa koneksi Anda lalu coba lagi.')
        return
      }
    }
    setBusy(false)
    logout()
  }

  // The sidebar can sit in a transformed drawer, which would trap a fixed
  // dialog inside it.
  return createPortal(
    <ConfirmDialog
      allowInactive
      open={open}
      onClose={close}
      onConfirm={() => { void confirm() }}
      title="Keluar dari PayLanggan?"
      description="Anda perlu masuk lagi untuk membuka dashboard di perangkat ini."
      confirmLabel={all ? 'Keluar dari semua perangkat' : 'Keluar'}
      tone="primary"
      busy={busy}
      error={error}
    >
      <label className="mt-4 flex items-start gap-3 text-[14px] leading-6 text-body">
        <input
          type="checkbox"
          checked={all}
          disabled={busy}
          onChange={(event) => setAll(event.target.checked)}
          className="mt-1 size-4 accent-brand focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand"
        />
        <span>Keluar juga dari semua perangkat lain yang memakai akun ini.</span>
      </label>
    </ConfirmDialog>,
    document.body,
  )
}
