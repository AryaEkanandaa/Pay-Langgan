import { describe, expect, it } from 'vitest'
import { installSummary, normalizeWebsite } from '../embedInstall'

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
