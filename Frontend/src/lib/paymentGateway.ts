import { ApiError, type BusinessPaymentGatewayDTO } from './api'

/** What the saved credentials are known to do, for the status line. */
export function gatewayStatusLabel(gateway: Pick<BusinessPaymentGatewayDTO, 'status'>) {
  return gateway.status === 'verified' ? 'Kredensial terverifikasi' : 'Kredensial tersimpan, belum terverifikasi'
}

/** The notice after a successful save. */
export function gatewaySavedNotice(gateway: Pick<BusinessPaymentGatewayDTO, 'status'>) {
  const check = gateway.status === 'verified'
    ? 'Kredensial sudah diterima oleh gateway.'
    : 'Gateway belum bisa dihubungi untuk memeriksa kredensial; pastikan key dan mode akunnya benar.'
  return `Konfigurasi gateway disimpan. ${check} Daftarkan URL webhook di dashboard gateway untuk menerima status pembayaran.`
}

/**
 * The message for a failed save. A 409 means payments are still open at the
 * current gateway; the server says which ones, so its text is shown as is.
 */
export function gatewaySaveError(err: unknown) {
  if (err instanceof ApiError && err.message) return err.message
  return 'Gagal menyimpan konfigurasi gateway.'
}

/** True when the save was refused because payments are still running. */
export function gatewayBusy(err: unknown) {
  return err instanceof ApiError && err.status === 409
}
