import { createContext, useCallback, useEffect, useRef, useState } from 'react'
import { getNotificationCounts, markActivitySeen as postActivitySeen, markWebhookLogsSeen, type NotificationCountsDTO } from '../lib/api'
import type { NavCounts } from '../lib/navigation'

const empty: NavCounts = { approvals: 0, activity: 0, webhooks: 0 }

/**
 * The sidebar's numbers (pending approvals, new activity, new webhook logs),
 * refreshed every 30 seconds while the tab is visible.
 */
export function useNavNotifications(token: string | undefined, enabled: boolean) {
  const [state, setState] = useState<NotificationCountsDTO | null>(null)
  const generation = useRef(0)
  const pending = useRef<AbortController | null>(null)

  const refresh = useCallback(async () => {
    if (!token || !enabled || document.hidden) return
    const revision = ++generation.current
    pending.current?.abort()
    const controller = new AbortController()
    pending.current = controller
    try {
      const next = await getNotificationCounts(token, controller.signal)
      if (!controller.signal.aborted && revision === generation.current) setState(next)
    } catch { /* Keep the last known numbers on a temporary network failure. */ }
  }, [token, enabled])

  const markWebhooksSeen = useCallback(async (through: string, signal: AbortSignal) => {
    if (!token || !enabled) return
    await markWebhookLogsSeen(token, through, signal)
    if (!signal.aborted) await refresh()
  }, [token, enabled, refresh])

  const markActivitySeen = useCallback(async (through: string, signal: AbortSignal) => {
    if (!token || !enabled) return
    const revision = ++generation.current
    pending.current?.abort()
    const next = await postActivitySeen(token, through, signal)
    if (!signal.aborted && revision === generation.current) setState(next)
  }, [token, enabled])

  useEffect(() => {
    setState(null)
    void refresh()
    const timer = window.setInterval(() => void refresh(), 30_000)
    function visibility() {
      if (document.hidden) { generation.current++; pending.current?.abort() }
      else void refresh()
    }
    document.addEventListener('visibilitychange', visibility)
    return () => {
      generation.current++
      pending.current?.abort()
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', visibility)
    }
  }, [refresh])

  const counts: NavCounts = state ? { approvals: state.approvals, activity: state.activity, webhooks: state.webhooks } : empty
  return { counts, refresh, markWebhooksSeen, markActivitySeen }
}

export const NavNotificationsContext = createContext<ReturnType<typeof useNavNotifications> | null>(null)
