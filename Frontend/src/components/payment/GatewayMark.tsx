import xenditLogo from '../../assets/gateways/xendit.png'
import midtransLogo from '../../assets/gateways/midtrans.svg'

export type GatewayProvider = 'xendit' | 'midtrans'

export const gatewayInfo = {
  xendit: { name: 'Xendit', description: 'Terima pembayaran kartu pelanggan melalui akun Xendit bisnis Anda.', documentation: 'https://docs.xendit.co/docs/payments-integration-setup' },
  midtrans: { name: 'Midtrans', description: 'Hubungkan akun Midtrans untuk menerima pembayaran kartu pelanggan.', documentation: 'https://docs.midtrans.com/docs/access-keys' },
}

/** The gateway's logo on its brand background. */
export default function GatewayMark({ provider, compact = false }: { provider: GatewayProvider; compact?: boolean }) {
  return <span className={`flex h-10 ${compact ? 'w-10 px-1' : 'w-20 px-3'} shrink-0 items-center justify-center rounded-xl ${provider === 'midtrans' ? 'bg-[#002f50]' : 'bg-white'}`}><img src={provider === 'xendit' ? xenditLogo : midtransLogo} alt={`Logo ${gatewayInfo[provider].name}`} className="max-h-7 w-full object-contain" /></span>
}
