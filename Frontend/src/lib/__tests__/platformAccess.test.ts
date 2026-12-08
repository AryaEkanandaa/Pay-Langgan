import { describe, expect, it } from 'vitest'
import { accessBanner, daysLeft, isReadOnly, platformAccess, platformStatusLabel, scheduledPriceDate, scheduledPriceNote } from '../platformAccess'

const now = new Date('2026-12-08T10:00:00Z')

describe('daysLeft', () => {
  it('rounds partial days up and stops at zero', () => {
    expect(daysLeft('2026-12-08T11:00:00Z', now)).toBe(1)
    expect(daysLeft('2026-12-15T10:00:00Z', now)).toBe(7)
    expect(daysLeft('2026-12-08T09:00:00Z', now)).toBe(0)
    expect(daysLeft(null, now)).toBe(0)
  })
})

describe('platformAccess', () => {
  it('reads trial, grace and inactive from the subscription', () => {
    expect(platformAccess(null, now)).toEqual({ kind: 'ok' })
    expect(platformAccess({ status: 'trialing', trial_ends_at: '2026-12-11T10:00:00Z' }, now))
      .toEqual({ kind: 'trial', daysLeft: 3, endsAt: '2026-12-11T10:00:00Z' })
    expect(platformAccess({ status: 'past_due', grace_ends_at: '2026-12-09T09:00:00Z' }, now))
      .toEqual({ kind: 'grace', daysLeft: 1, endsAt: '2026-12-09T09:00:00Z' })
    expect(platformAccess({ status: 'inactive' }, now)).toEqual({ kind: 'inactive' })
    expect(platformAccess({ status: 'active' }, now)).toEqual({ kind: 'ok' })
  })

  it('makes only an inactive account read-only', () => {
    expect(isReadOnly({ kind: 'inactive' })).toBe(true)
    expect(isReadOnly({ kind: 'grace', daysLeft: 1, endsAt: '' })).toBe(false)
  })
})

describe('accessBanner', () => {
  it('counts down the trial and the grace period', () => {
    expect(accessBanner({ kind: 'trial', daysLeft: 5, endsAt: '' }, true)?.text).toContain('tersisa 5 hari')
    expect(accessBanner({ kind: 'trial', daysLeft: 1, endsAt: '' }, true)?.text).toContain('berakhir hari ini')
    expect(accessBanner({ kind: 'grace', daysLeft: 1, endsAt: '' }, true)?.text).toContain('tidak aktif besok')
    expect(accessBanner({ kind: 'grace', daysLeft: 4, endsAt: '' }, true)?.tone).toBe('warning')
    expect(accessBanner({ kind: 'ok' }, true)).toBeNull()
  })

  it('tells staff to ask an admin', () => {
    const banner = accessBanner({ kind: 'inactive' }, false)
    expect(banner?.tone).toBe('danger')
    expect(banner?.text).toContain('data hanya bisa dilihat')
    expect(banner?.text).toContain('Minta admin')
  })
})

describe('platformStatusLabel', () => {
  it('names the new statuses', () => {
    expect(platformStatusLabel('trialing')).toEqual(['Masa coba', 'info'])
    expect(platformStatusLabel('inactive')).toEqual(['Tidak aktif', 'void'])
    expect(platformStatusLabel('past_due')).toEqual(['Masa tenggang', 'waiting'])
    expect(platformStatusLabel(null)[0]).toBe('Belum berlangganan')
  })
})

describe('scheduled price', () => {
  it('describes a scheduled change and its date', () => {
    expect(scheduledPriceNote({ amount: 300000, pending_price: null, pending_price_effective_at: null })).toBeNull()
    const note = scheduledPriceNote({ amount: 300000, pending_price: 350000, pending_price_effective_at: '2027-01-07T10:00:00Z' })
    expect(note).toContain('7 Januari 2027')
    expect(note).toMatch(/300\.000.*350\.000/)
    expect(scheduledPriceDate(now).toISOString()).toBe('2027-01-07T10:00:00.000Z')
  })
})
