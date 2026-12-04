import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError, type ListResult } from '../lib/api'

/**
 * Loads one page of a list and reloads when `deps` change. Responses that
 * arrive after a newer request are ignored, so fast filter changes never show
 * stale rows.
 */
export function usePagedList<T>(
  load: ((page: number, signal: AbortSignal) => Promise<ListResult<T>>) | null,
  deps: unknown[],
  fallbackError: string,
) {
  const [page, setPage] = useState(1)
  const [result, setResult] = useState<ListResult<T> | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const latest = useRef(0)
  const [reloadKey, setReloadKey] = useState(0)

  // Filters reset the page; the page itself is a separate dependency.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => setPage(1), deps)

  const run = useCallback(() => {
    if (!load) return undefined
    const id = ++latest.current
    const controller = new AbortController()
    setLoading(true)
    setError(null)
    load(page, controller.signal)
      .then((next) => { if (id === latest.current) setResult(next) })
      .catch((err) => {
        if (id !== latest.current || controller.signal.aborted) return
        setError(err instanceof ApiError ? err.message : fallbackError)
      })
      .finally(() => { if (id === latest.current) setLoading(false) })
    return controller
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, reloadKey, ...deps])

  useEffect(() => {
    const controller = run()
    return () => controller?.abort()
  }, [run])

  const totalPages = result ? Math.max(1, Math.ceil(result.total / Math.max(1, result.limit))) : 1
  return {
    items: result?.items ?? [],
    total: result?.total ?? 0,
    page,
    totalPages,
    setPage,
    loading,
    error,
    reload: () => setReloadKey((key) => key + 1),
  }
}
