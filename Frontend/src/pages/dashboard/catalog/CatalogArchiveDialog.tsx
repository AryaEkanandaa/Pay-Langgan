import { useState } from 'react'
import ConfirmDialog from '../../../components/ui/ConfirmDialog'
import { useAuth } from '../../../context/AuthContext'
import { setCatalogArchived } from '../../../lib/api'
import { archiveConfirmCopy, type ArchivableKind } from '../../../lib/catalog'

export interface ArchiveTarget {
  kind: ArchivableKind
  id: string
  name: string
  /** Whether the item is archived now; confirming flips it. */
  archived: boolean
}

interface CatalogArchiveDialogProps {
  target: ArchiveTarget | null
  onClose: () => void
  /** Runs after the change is saved, e.g. to reload the catalog. */
  onDone: () => Promise<void>
}

/** Confirms archiving or restoring a product, plan or add-on before it happens. */
export default function CatalogArchiveDialog({ target, onClose, onDone }: CatalogArchiveDialogProps) {
  const { auth } = useAuth()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const copy = target ? archiveConfirmCopy(target.kind, !target.archived) : null

  function close() {
    if (busy) return
    setError(null)
    onClose()
  }

  async function confirm() {
    if (!target || !auth || busy) return
    setBusy(true)
    setError(null)
    try {
      await setCatalogArchived(auth.token, target.kind, target.id, !target.archived)
      await onDone()
      onClose()
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : target.archived ? 'Gagal memulihkan.' : 'Gagal mengarsipkan.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <ConfirmDialog
      open={Boolean(target)}
      onClose={close}
      onConfirm={() => void confirm()}
      tone="primary"
      title={copy?.title ?? ''}
      description={
        <>
          {copy?.noun} <strong className="text-ink">{target?.name}</strong> {copy?.effect}
        </>
      }
      confirmLabel={copy?.confirmLabel ?? ''}
      busy={busy}
      error={error}
    />
  )
}
