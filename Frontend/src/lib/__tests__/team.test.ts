import { afterEach, describe, expect, it, vi } from 'vitest'
import { memberCountLabel } from '../../components/team/memberCount'
import type { UserDTO } from '../api'

const member = (id: string, active = true): UserDTO => ({ id, business_id: 'b', name: id, email: `${id}@x.id`, role: 'sales', active })

describe('team member API', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('changes a role with PATCH and revokes with POST', async () => {
    const calls: Array<[string, RequestInit]> = []
    vi.stubGlobal('fetch', vi.fn(async (url: string, init: RequestInit) => {
      calls.push([url, init])
      return Response.json({ success: true, data: member('u1') })
    }))
    const { updateUserRole, deactivateUser } = await import('../api')
    await updateUserRole('t', 'u1', 'finance')
    await deactivateUser('t', 'u1')
    expect(calls[0][0]).toMatch(/\/api\/v1\/users\/u1$/)
    expect(calls[0][1].method).toBe('PATCH')
    expect(calls[0][1].body).toBe('{"role":"finance"}')
    expect(calls[1][0]).toMatch(/\/api\/v1\/users\/u1\/deactivate$/)
    expect(calls[1][1].method).toBe('POST')
  })

  it('shows the backend message as is', async () => {
    const message = 'Bisnis harus memiliki setidaknya satu admin aktif. Jadikan anggota lain admin terlebih dahulu.'
    vi.stubGlobal('fetch', vi.fn(async () => Response.json({ success: false, message }, { status: 409 })))
    const { deactivateUser } = await import('../api')
    await expect(deactivateUser('t', 'u1')).rejects.toThrow(message)
  })

  it('counts revoked members separately', () => {
    expect(memberCountLabel([member('a'), member('b')])).toBe('2 anggota')
    expect(memberCountLabel([member('a'), member('b', false)])).toBe('1 anggota aktif, 1 nonaktif')
  })
})
