import { describe, expect, it } from 'vitest'
import { ApiError } from '../api'
import { gatewayBusy, gatewaySaveError, gatewaySavedNotice, gatewayStatusLabel } from '../paymentGateway'

describe('payment gateway settings', () => {
  it('labels verified and unverified credentials', () => {
    expect(gatewayStatusLabel({ status: 'verified' })).toBe('Kredensial terverifikasi')
    expect(gatewayStatusLabel({ status: 'configured' })).toBe('Kredensial tersimpan, belum terverifikasi')
  })

  it('says whether the gateway accepted the key after saving', () => {
    expect(gatewaySavedNotice({ status: 'verified' })).toContain('sudah diterima')
    expect(gatewaySavedNotice({ status: 'configured' })).toContain('belum bisa dihubungi')
  })

  it('shows the server message when open payments block the change', () => {
    const busy = new ApiError('Gateway pembayaran belum bisa diganti karena masih ada 1 checkout pelanggan yang sedang dibayar.', 409)
    expect(gatewayBusy(busy)).toBe(true)
    expect(gatewaySaveError(busy)).toBe(busy.message)
    expect(gatewayBusy(new ApiError('Xendit menolak kredensial ini.', 400))).toBe(false)
    expect(gatewaySaveError(new Error('boom'))).toBe('Gagal menyimpan konfigurasi gateway.')
  })
})
