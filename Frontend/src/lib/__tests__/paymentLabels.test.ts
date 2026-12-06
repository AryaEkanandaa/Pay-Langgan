import { describe, expect, it } from 'vitest'
import { failureNote, failureReasonLabel } from '../paymentLabels'

describe('failure reasons', () => {
  it('reads known failure codes and keeps unknown ones', () => {
    expect(failureReasonLabel('amount_outside_consent')).toMatch(/di luar batas persetujuan autopay/)
    expect(failureReasonLabel('charge_outcome_uncertain')).toBe('Hasil debit belum pasti')
    expect(failureReasonLabel('something_new')).toBe('something_new')
  })

  it('explains a charge autopay skipped', () => {
    expect(failureNote('amount_outside_consent')).toMatch(/tidak didebit/)
    expect(failureNote('charge_outcome_uncertain')).toBeNull()
    expect(failureNote(null)).toBeNull()
  })
})
