import { describe, expect, it } from 'vitest'
import { installProgress, installSummary, normalizeWebsite, readingStepIndex } from '../embedInstall'

const now = new Date('2026-12-03T10:00:00Z')

describe('installSummary', () => {
  it('shows when and with how many buttons the script was seen', () => {
    const summary = installSummary({ origin: 'https://toko.example', install_status: 'installed', last_seen_at: '2026-12-03T09:55:00Z', checkout_buttons: 3 }, now)
    expect(summary.tone).toBe('paid')
    expect(summary.label).toBe('Terpasang')
    expect(summary.detail).toMatch(/^Terakhir terlihat 5 menit.*lalu, 3 tombol checkout\.$/)
    expect(installSummary({ origin: 'https://toko.example', install_status: 'installed', last_seen_at: '2026-12-03T09:55:00Z', checkout_buttons: 0 }, now).detail).toContain('belum ada tombol checkout')
  })

  it('explains what to do when the script was not seen', () => {
    expect(installSummary({ origin: '', install_status: 'not_seen', last_seen_at: null, checkout_buttons: null }, now)).toMatchObject({ tone: 'waiting', label: 'Belum terdeteksi' })
    expect(installSummary({ origin: '', install_status: 'not_seen', last_seen_at: null, checkout_buttons: null }, now).detail).toContain('domain')
    expect(installSummary({ origin: 'https://toko.example', install_status: 'not_seen', last_seen_at: null, checkout_buttons: null }, now).detail).toContain('<head>')
  })
})

describe('normalizeWebsite', () => {
  it('accepts a domain or an origin', () => {
    expect(normalizeWebsite('tokoanda.com')).toBe('https://tokoanda.com')
    expect(normalizeWebsite(' https://Toko.Example/ ')).toBe('https://toko.example')
    expect(normalizeWebsite('http://localhost:3000')).toBe('http://localhost:3000')
    expect(normalizeWebsite('')).toBe('')
  })

  it('rejects paths and plain http', () => {
    expect(normalizeWebsite('https://toko.example/harga')).toBeNull()
    expect(normalizeWebsite('http://toko.example')).toBeNull()
    expect(normalizeWebsite('https://toko.example?x=1')).toBeNull()
  })
})

describe('installProgress', () => {
  const site = { revoked_at: null, install_status: 'not_seen' as const, last_seen_at: null, checkout_buttons: null }

  it('has nothing done before an integration ID exists', () => {
    const steps = installProgress(null, now)
    expect(steps.map((step) => step.id)).toEqual(['skrip', 'tombol', 'periksa'])
    expect(steps.every((step) => !step.done)).toBe(true)
    expect(steps.map((step) => step.status)).toEqual(['Belum ada ID integrasi', 'Belum ada tombol terlihat', 'Belum terdeteksi'])
  })

  it('marks the script step done for an active ID only', () => {
    expect(installProgress(site, now)[0]).toMatchObject({ done: true, status: 'Skrip siap disalin' })
    expect(installProgress({ ...site, revoked_at: '2026-12-01T00:00:00Z' }, now)[0].done).toBe(false)
  })

  it('reads buttons and detection from the latest ping', () => {
    const seen = installProgress({ ...site, install_status: 'installed', last_seen_at: '2026-12-03T09:57:00Z', checkout_buttons: 2 }, now)
    expect(seen[1]).toMatchObject({ done: true, status: '2 tombol terlihat di website' })
    expect(seen[2].done).toBe(true)
    expect(seen[2].status).toMatch(/^Terdeteksi 3 menit.*lalu$/)
    const noButtons = installProgress({ ...site, install_status: 'installed', last_seen_at: '2026-12-03T09:57:00Z', checkout_buttons: 0 }, now)
    expect(noButtons[1]).toMatchObject({ done: false, status: 'Belum ada tombol terlihat' })
    expect(noButtons[2].done).toBe(true)
  })
})

describe('readingStepIndex', () => {
  it('is the first card before any card reaches the line', () => {
    expect(readingStepIndex([300, 900, 1500], 200, false)).toBe(0)
  })

  it('is the last card whose top passed the line', () => {
    expect(readingStepIndex([-600, 150, 800], 200, false)).toBe(1)
    expect(readingStepIndex([-1200, -400, 200], 200, false)).toBe(2)
  })

  it('is the last card at the bottom of the page', () => {
    expect(readingStepIndex([-900, -100, 450], 200, true)).toBe(2)
  })

  it('is -1 without cards', () => {
    expect(readingStepIndex([], 200, false)).toBe(-1)
  })
})
