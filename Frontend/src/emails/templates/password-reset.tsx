import { Section, Text } from '@react-email/components'
import type { AccessLinkProps } from '../types'
import { copy } from '../lib/i18n'
import { colors, theme } from '../lib/theme'
import { EmailLayout } from '../components/EmailLayout'
import { AccessLinkBody } from '../components/AccessLinkBody'

function PasswordResetEmail(props: AccessLinkProps) {
  const { brand } = props
  const strings = copy.passwordReset
  const { accent } = theme(brand.brandColor)
  return <EmailLayout brand={brand} preheader={strings.preheader} closing={strings.ignore} sentVia={strings.sentVia}>
    <Section style={{ borderBottom: `4px solid ${accent}`, paddingBottom: 18, marginBottom: 22 }}>
      <Text className="email-ink" style={{ margin: 0, color: colors.ink, fontSize: 18, lineHeight: '24px', fontWeight: 700 }}>{brand.name}</Text>
    </Section>
    <AccessLinkBody {...props} title={strings.title} intro={strings.intro} cta={strings.cta} ignore={strings.ignore} />
  </EmailLayout>
}

PasswordResetEmail.PreviewProps = {
  brand: { name: 'PayLanggan', brandColor: '#3B4EFF' },
  recipient: 'admin@example.com',
  link: 'https://app.paylanggan.example/reset-password#token=preview',
  expiresInMinutes: 15,
} satisfies AccessLinkProps

export default PasswordResetEmail
