import { describe, expect, it } from 'vitest'
import { emailRegistry } from '../registry'
import { renderEmail } from '../render'
import type { EmailType } from '../types'

const expectedTypes = ['payment-success', 'invoice-issued', 'payment-failed', 'trial-started', 'trial-ending', 'portal-link', 'password-reset', 'platform-notice'] as const satisfies readonly EmailType[]

describe('transactional email registry', () => {
  it('registers every template in this stage', () => {
    expect(Object.keys(emailRegistry).sort()).toEqual([...expectedTypes].sort())
  })

  it('renders payment success HTML and plain text', async () => {
    const result = await renderEmail('payment-success', emailRegistry['payment-success'].previewProps)
    expect(result.subject).toContain('INV-20261008-tlwp6pgc')
    expect(result.subject).toContain('Rp 218.500')
    expect(result.html).toContain('Dikirim melalui PayLanggan untuk Kelana Workspace')
    expect(result.text).toContain('Arya Ekananda')
    expect(result.html).toMatchSnapshot()
  })

  it('renders invoice issued HTML and plain text', async () => {
    const result = await renderEmail('invoice-issued', emailRegistry['invoice-issued'].previewProps)
    expect(result.subject).toContain('INV-20261015-001')
    expect(result.html).toContain('Bayar sekarang')
    expect(result.text).toContain('Profesional Bulanan')
    expect(result.html).toMatchSnapshot()
  })

  it('renders payment failure HTML and plain text', async () => {
    const result = await renderEmail('payment-failed', emailRegistry['payment-failed'].previewProps)
    expect(result.subject).toContain('INV-20261015-002')
    expect(result.html).toContain('Bank penerbit menolak pembayaran kartu')
    expect(result.text).toContain('Perbarui metode pembayaran')
    expect(result.html).toMatchSnapshot()
  })

  it('applies custom subject and message to trial emails', async () => {
    const ending = await renderEmail('trial-ending', { ...emailRegistry['trial-ending'].previewProps, subjectOverride: 'Trial Anda hampir selesai', messageOverride: 'Pesan khusus trial berakhir' })
    expect(ending.subject).toBe('Trial Anda hampir selesai')
    expect(ending.text).toContain('Pesan khusus trial berakhir')
    expect(ending.text).not.toContain('Masa trial paket')
    const started = await renderEmail('trial-started', { ...emailRegistry['trial-started'].previewProps, subjectOverride: 'Selamat datang', messageOverride: 'Pesan khusus trial dimulai' })
    expect(started.subject).toBe('Selamat datang')
    expect(started.text).toContain('Pesan khusus trial dimulai')
    // The billing notice is never replaced by custom text.
    expect(started.text).toMatch(/Tidak ada biaya paket yang ditagihkan hari ini/)
  })

  it('renders trial ending HTML and plain text', async () => {
    const result = await renderEmail('trial-ending', emailRegistry['trial-ending'].previewProps)
    expect(result.subject).toBe('Trial segera berakhir - Kelana Workspace')
    expect(result.html).toContain('Profesional Bulanan')
    expect(result.text).toContain('Trial segera berakhir')
  })

  it('renders the customer portal link with expiry, warning and fallback text', async () => {
    const result = await renderEmail('portal-link', emailRegistry['portal-link'].previewProps)
    expect(result.subject).toBe('Tautan portal pelanggan - Kelana Workspace')
    expect(result.html).toContain('Masuk ke portal pelanggan')
    expect(result.text).toContain('15 menit')
    expect(result.text).toContain('Jangan bagikan tautan ini')
    expect(result.text).toContain('https://app.paylanggan.example/portal/site_preview#token=preview')
  })

  it('renders the password reset email under the platform brand', async () => {
    const result = await renderEmail('password-reset', emailRegistry['password-reset'].previewProps)
    expect(result.subject).toBe('Atur ulang password PayLanggan')
    expect(result.html).toContain('Dikirim oleh PayLanggan.')
    expect(result.html).not.toContain('Dikirim melalui PayLanggan untuk')
    expect(result.text).toContain('Password Anda belum berubah')
  })

  it('renders the PayLanggan notice with its points and payment button', async () => {
    const result = await renderEmail('platform-notice', emailRegistry['platform-notice'].previewProps)
    expect(result.subject).toBe('Akun PayLanggan menjadi tidak aktif besok')
    expect(result.html).toContain('Dikirim oleh PayLanggan.')
    expect(result.html).toContain('/dashboard/bayar-paylanggan')
    expect(result.text).toContain('data tidak bisa ditambah')
    expect(result.text).toContain('Bayar sekarang')
  })

  it('keeps the fallback link when the button is hidden for a local http link', async () => {
    const props = { ...emailRegistry['portal-link'].previewProps, link: 'http://localhost:5173/portal/site#token=abc' }
    const result = await renderEmail('portal-link', props)
    expect(result.html).not.toContain('Masuk ke portal pelanggan</a>')
    expect(result.text).toContain('http://localhost:5173/portal/site#token=abc')
  })
})
