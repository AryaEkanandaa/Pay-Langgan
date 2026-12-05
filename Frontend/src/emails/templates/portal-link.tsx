import { Img, Section, Text } from '@react-email/components'
import type { AccessLinkProps } from '../types'
import { copy } from '../lib/i18n'
import { safeLogoUrl } from '../lib/format'
import { colors, theme } from '../lib/theme'
import { EmailLayout } from '../components/EmailLayout'
import { AccessLinkBody } from '../components/AccessLinkBody'

function PortalLinkEmail(props: AccessLinkProps) {
  const { brand } = props
  const strings = copy.portalLink
  const logo = safeLogoUrl(brand.logoUrl)
  const { accent } = theme(brand.brandColor)
  return <EmailLayout brand={brand} preheader={strings.preheader(brand.name)}>
    <Section style={{ borderBottom: `4px solid ${accent}`, paddingBottom: 18, marginBottom: 22 }}>
      {logo && <Img src={logo} alt={`Logo ${brand.name}`} width="90" height="60" style={{ display: 'block', maxWidth: 90, maxHeight: 60, objectFit: 'contain' }} />}
      <Text className="email-ink" style={{ margin: logo ? '8px 0 0' : 0, color: colors.ink, fontSize: 18, lineHeight: '24px', fontWeight: 700 }}>{brand.name}</Text>
    </Section>
    <AccessLinkBody {...props} title={strings.title(brand.name)} intro={strings.intro} cta={strings.cta} ignore={strings.ignore} />
  </EmailLayout>
}

PortalLinkEmail.PreviewProps = {
  brand: { name: 'Kelana Workspace', brandColor: '#3B4EFF' },
  recipient: 'arya@example.com',
  link: 'https://app.paylanggan.example/portal/site_preview#token=preview',
  expiresInMinutes: 15,
} satisfies AccessLinkProps

export default PortalLinkEmail
