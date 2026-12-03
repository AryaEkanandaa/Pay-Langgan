import { useState } from 'react'

/**
 * State for a confirmation dialog: which item is being confirmed, whether the
 * action is running, and the error to show inside the dialog when it fails.
 */
export function useConfirmAction<T>() {
  const [target, setTarget] = useState<T | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  function ask(item: T) {
    setError(null)
    setTarget(item)
  }

  function close() {
    if (!busy) setTarget(null)
  }

  async function run(action: (item: T) => Promise<void>, fallbackError: string) {
    if (target === null || busy) return
    setBusy(true)
    setError(null)
    try {
      await action(target)
      setTarget(null)
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : fallbackError)
    } finally {
      setBusy(false)
    }
  }

  return { target, open: target !== null, busy, error, ask, close, run }
}
