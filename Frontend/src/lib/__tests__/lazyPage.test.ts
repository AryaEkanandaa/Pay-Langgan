import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadOrReload } from '../lazyPage'

function memoryStorage() {
  const values = new Map<string, string>()
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => { values.set(key, value) },
    removeItem: (key: string) => { values.delete(key) },
  }
}

describe('loadOrReload', () => {
  let storage: ReturnType<typeof memoryStorage>
  beforeEach(() => {
    storage = memoryStorage()
    vi.stubGlobal('sessionStorage', storage)
  })
  afterEach(() => vi.unstubAllGlobals())

  it('returns the page and clears the reload marker', async () => {
    storage.setItem('paylanggan:chunk-reload', '1')
    const reload = vi.fn()
    await expect(loadOrReload(async () => 'page', reload)).resolves.toBe('page')
    expect(reload).not.toHaveBeenCalled()
    expect(storage.getItem('paylanggan:chunk-reload')).toBeNull()
  })

  it('reloads once when a page file is missing after a deploy', async () => {
    const reload = vi.fn()
    const pending = loadOrReload(() => Promise.reject(new Error('chunk')), reload)
    let settled = false
    pending.then(() => { settled = true }, () => { settled = true })
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(reload).toHaveBeenCalledTimes(1)
    expect(settled).toBe(false)
    expect(storage.getItem('paylanggan:chunk-reload')).toBe('1')
  })

  it('shows the error instead of reloading again', async () => {
    storage.setItem('paylanggan:chunk-reload', '1')
    const reload = vi.fn()
    await expect(loadOrReload(() => Promise.reject(new Error('chunk')), reload)).rejects.toThrow('chunk')
    expect(reload).not.toHaveBeenCalled()
  })

  it('does not reload when storage is unavailable, so it cannot loop', async () => {
    vi.stubGlobal('sessionStorage', { getItem: () => { throw new Error('blocked') }, setItem: () => {}, removeItem: () => {} })
    const reload = vi.fn()
    await expect(loadOrReload(() => Promise.reject(new Error('chunk')), reload)).rejects.toThrow('chunk')
    expect(reload).not.toHaveBeenCalled()
  })
})
