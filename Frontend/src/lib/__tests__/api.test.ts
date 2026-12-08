import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

describe('api request', () => {
  let events: string[]

  beforeEach(() => {
    events = []
    const target = new EventTarget()
    target.addEventListener('paylanggan:unauthorized', () => events.push('unauthorized'))
    vi.stubGlobal('window', target)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('signs out when an authenticated request returns 401', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('request cannot be resolved', { status: 401 })))
    const { getDashboardSummary, ApiError } = await import('../api')
    const error = await getDashboardSummary('expired-token').catch((err: unknown) => err)
    expect(error).toBeInstanceOf(ApiError)
    expect((error as InstanceType<typeof ApiError>).status).toBe(401)
    expect(events).toEqual(['unauthorized'])
  })

  it('does not sign out when login itself returns 401', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Response.json({ success: false, message: 'unauthorized' }, { status: 401 })))
    const { login } = await import('../api')
    await expect(login({ email: 'a@b.c', password: 'x' })).rejects.toThrow('unauthorized')
    expect(events).toEqual([])
  })

  it('does not sign the dashboard out when a customer portal session ends', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Response.json({ success: false, message: 'Sesi portal berakhir.' }, { status: 401 })))
    const { portalRequest, ApiError } = await import('../api')
    const error = await portalRequest('pl_site_x', '/overview', { token: 'portal-token' }).catch((err: unknown) => err)
    expect(error).toBeInstanceOf(ApiError)
    expect((error as InstanceType<typeof ApiError>).status).toBe(401)
    expect((error as Error).message).toBe('Sesi portal berakhir.')
    expect(events).toEqual([])
  })

  it('ends the session on the server without a sign-out event', async () => {
    const fetchMock = vi.fn(async (_url: string, _init: RequestInit) => Response.json({ success: false, message: 'Sesi telah berakhir.' }, { status: 401 }))
    vi.stubGlobal('fetch', fetchMock)
    const { logoutSession } = await import('../api')
    await expect(logoutSession('token-a', true)).rejects.toThrow('Sesi telah berakhir.')
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toMatch(/\/api\/v1\/logout$/)
    expect(init.method).toBe('POST')
    expect(JSON.parse(String(init.body))).toEqual({ all: true })
    expect(new Headers(init.headers).get('Authorization')).toBe('Bearer token-a')
    expect(events).toEqual([])
  })

  it('reports a portal that cannot be reached in Indonesian', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('Failed to fetch') }))
    const { portalRequest } = await import('../api')
    await expect(portalRequest('pl_site_x', '/request-link', { body: { email: 'a@b.c' } })).rejects.toThrow('Tidak dapat terhubung ke server')
  })

  it('shows an Indonesian sentence for a 500 with an English server text', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Response.json({ success: false, message: 'Failed to retrieve customers' }, { status: 500 })))
    const { login } = await import('../api')
    await expect(login({ email: 'a@b.c', password: 'x' })).rejects.toThrow('Terjadi kesalahan di server')
  })

  it('reports a server that cannot be reached', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('Failed to fetch') }))
    const { login } = await import('../api')
    await expect(login({ email: 'a@b.c', password: 'x' })).rejects.toThrow('Tidak dapat terhubung ke server')
  })

  it('stops waiting after the timeout', async () => {
    vi.useFakeTimers()
    vi.stubGlobal('fetch', vi.fn((_url: string, init: RequestInit) => new Promise((_resolve, reject) => {
      init.signal?.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    })))
    const { login } = await import('../api')
    const pending = login({ email: 'a@b.c', password: 'x' }).catch((err: Error) => err)
    await vi.advanceTimersByTimeAsync(30_000)
    expect((await pending as Error).message).toContain('Server tidak merespons')
  })

  it('keeps a caller cancellation as an AbortError', async () => {
    vi.stubGlobal('fetch', vi.fn((_url: string, init: RequestInit) => new Promise((_resolve, reject) => {
      init.signal?.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    })))
    const { getWebhookLogs } = await import('../api')
    const controller = new AbortController()
    const pending = getWebhookLogs('token', 1, '', '', controller.signal).catch((err: Error) => err)
    controller.abort()
    expect((await pending as Error).name).toBe('AbortError')
  })
})
