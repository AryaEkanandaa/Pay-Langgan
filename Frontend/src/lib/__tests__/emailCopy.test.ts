import { describe, expect, it } from 'vitest'
import { compactEmailCopy, emailCopyKinds, fillPlaceholders, readEmailCopy, unknownPlaceholders, validateEmailCopy } from '../emailCopy'

describe('email copy', () => {
  it('reads per-kind text and the older invoice fields', () => {
    expect(readEmailCopy({ email_subject: 'Lama {{invoice_number}}', email_message: '' })).toEqual({ invoice_issued: { subject: 'Lama {{invoice_number}}', message: '' } })
    expect(readEmailCopy({
      email_subject: 'Lama',
      emails: { invoice_issued: { subject: 'Baru' }, trial_ending: { subject: '', message: 'Pesan' }, welcome: { subject: 'x' }, invoice_due: { subject: '', message: '' } },
    })).toEqual({ invoice_issued: { subject: 'Baru', message: '' }, trial_ending: { subject: '', message: 'Pesan' } })
    expect(readEmailCopy(null)).toEqual({})
  })

  it('drops kinds without custom text', () => {
    expect(compactEmailCopy({ invoice_due: { subject: ' ', message: '' }, payment_failed: { subject: 'A', message: '' } })).toEqual({ payment_failed: { subject: 'A', message: '' } })
  })

  it('validates placeholders and limits like the backend', () => {
    expect(validateEmailCopy('payment_failed', { subject: 'Gagal {{invoice_number}}', message: '{{failure_reason}}' })).toBeNull()
    expect(validateEmailCopy('invoice_issued', { subject: '', message: '{{failure_reason}}' })).toContain('{{failure_reason}}')
    expect(validateEmailCopy('trial_started', { subject: '{{invoice_number}}', message: '' })).toContain('{{invoice_number}}')
    expect(validateEmailCopy('invoice_due', { subject: 'a\nb', message: '' })).toBe('Subjek harus satu baris.')
    expect(validateEmailCopy('invoice_due', { subject: 'a'.repeat(151), message: '' })).toContain('150')
    expect(validateEmailCopy('invoice_due', { subject: '', message: 'é'.repeat(1000) })).toBeNull()
    expect(validateEmailCopy('invoice_due', { subject: '', message: 'é'.repeat(1001) })).toContain('1000')
    expect(unknownPlaceholders('trial_ending', '{{plan}} {{ plan }} {{x}} {{ tidak lengkap')).toEqual([' plan ', 'x'])
  })

  it('uses only allowed placeholders in the built-in text', () => {
    for (const entry of emailCopyKinds) expect(validateEmailCopy(entry.kind, entry.defaults)).toBeNull()
  })

  it('fills known placeholders and leaves the rest', () => {
    expect(fillPlaceholders('Halo {{customer_name}}, {{unknown}}', { customer_name: 'Arya' })).toBe('Halo Arya, {{unknown}}')
  })
})
