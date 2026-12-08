import { Section, Text } from '@react-email/components'
import type { PlatformNoticeProps } from '../types'
import { colors, theme } from '../lib/theme'
import { EmailLayout } from '../components/EmailLayout'
import { CtaButton } from '../components/CtaButton'

// PayLanggan's own notices to business admins: trial and payment reminders,
// inactive account, price changes. The text is written by the API.
function PlatformNoticeEmail({ brand, heading, paragraphs, items, actionLabel, actionUrl }: PlatformNoticeProps) {
  const { accent } = theme(brand.brandColor)
  return <EmailLayout brand={brand} preheader={paragraphs[0] ?? heading} closing="Terima kasih telah memakai PayLanggan." sentVia="Dikirim oleh PayLanggan.">
    <Section style={{ borderBottom: `4px solid ${accent}`, paddingBottom: 18, marginBottom: 22 }}>
      <Text className="email-ink" style={{ margin: 0, color: colors.ink, fontSize: 18, lineHeight: '24px', fontWeight: 700 }}>{brand.name}</Text>
    </Section>
    <Text className="email-ink" style={{ margin: '0 0 12px', color: colors.ink, fontSize: 22, lineHeight: '28px', fontWeight: 700 }}>{heading}</Text>
    {paragraphs.map((paragraph, index) => (
      <Text key={index} className="email-ink" style={{ margin: '0 0 10px', color: colors.ink, fontSize: 14, lineHeight: '22px' }}>{paragraph}</Text>
    ))}
    {items && items.length > 0 && <Section style={{ margin: '4px 0 0', padding: '12px 16px', border: `1px solid ${colors.line}`, borderRadius: 12 }}>
      {items.map((item, index) => (
        <Text key={index} className="email-ink" style={{ margin: index === 0 ? 0 : '6px 0 0', color: colors.ink, fontSize: 13, lineHeight: '20px' }}>{`• ${item}`}</Text>
      ))}
    </Section>}
    <CtaButton href={actionUrl} brandColor={brand.brandColor}>{actionLabel}</CtaButton>
  </EmailLayout>
}

PlatformNoticeEmail.PreviewProps = {
  brand: { name: 'PayLanggan', brandColor: '#3B4EFF' },
  recipient: 'admin@example.com',
  subject: 'Akun PayLanggan menjadi tidak aktif besok',
  heading: 'Akun Anda menjadi tidak aktif besok',
  paragraphs: ['Tagihan PayLanggan belum dibayar. Pada 15 Desember 2026 akun Anda menjadi tidak aktif, dan saat itu:'],
  items: [
    'Dashboard hanya bisa dilihat: data tidak bisa ditambah, diubah, atau dihapus.',
    'Invoice yang sudah terbit tetap bisa dibayar pelanggan, dan data tetap bisa diekspor.',
  ],
  actionLabel: 'Bayar sekarang',
  actionUrl: 'https://app.paylanggan.example/dashboard/bayar-paylanggan',
} satisfies PlatformNoticeProps

export default PlatformNoticeEmail
