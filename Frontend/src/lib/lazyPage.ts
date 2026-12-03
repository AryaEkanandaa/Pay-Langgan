import { lazy, type ComponentType } from 'react'

const RELOAD_KEY = 'paylanggan:chunk-reload'

/**
 * React.lazy for route pages. After a new deploy, a browser that still runs
 * the old version asks for page files that no longer exist; in that case the
 * page reloads once to pick up the new version instead of showing an error.
 */
export function lazyPage<T extends ComponentType<unknown>>(load: () => Promise<{ default: T }>) {
  return lazy(async () => {
    try {
      const module = await load()
      try { sessionStorage.removeItem(RELOAD_KEY) } catch { /* Storage may be unavailable. */ }
      return module
    } catch (error) {
      let reloaded = false
      try {
        reloaded = sessionStorage.getItem(RELOAD_KEY) === '1'
        if (!reloaded) sessionStorage.setItem(RELOAD_KEY, '1')
      } catch {
        reloaded = true
      }
      if (!reloaded) {
        window.location.reload()
        return new Promise<{ default: T }>(() => {})
      }
      throw error
    }
  })
}
