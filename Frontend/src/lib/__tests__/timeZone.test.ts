import { describe, expect, it } from 'vitest'
import { formatDate, formatDateTimeIn, timeZoneLabel } from '../format'

describe('time zone labels', () => {
  it('names the Indonesian zones', () => {
    expect(timeZoneLabel('Asia/Makassar')).toBe('WITA')
    expect(timeZoneLabel('Asia/Jakarta')).toBe('WIB')
    expect(timeZoneLabel('Asia/Jayapura')).toBe('WIT')
  })

  it('falls back to the zone itself for an unknown zone', () => {
    expect(timeZoneLabel('Not/AZone')).toBe('Not/AZone')
  })

  it('writes a date and time in the given zone', () => {
    const noonUTC = new Date('2026-12-08T12:00:00Z')
    expect(formatDateTimeIn('Asia/Jakarta', noonUTC)).toMatch(/^8 Desember 2026 pukul 19\.00 WIB$/)
    expect(formatDateTimeIn('Asia/Jayapura', noonUTC)).toMatch(/^8 Desember 2026 pukul 21\.00 WIT$/)
  })
})

describe('formatDate', () => {
  it('uses one short date style and a dash when empty', () => {
    expect(formatDate('2026-12-07T10:00:00Z')).toBe('7 Des 2026')
    expect(formatDate(null)).toBe('—')
  })
})
