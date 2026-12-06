import { Column, Img, Row, Section, Text } from '@react-email/components'
import type { TrialEndingProps } from '../types'
import { copy } from '../lib/i18n'
import { formatDate, safeLogoUrl } from '../lib/format'
import { colors } from '../lib/theme'
import { EmailLayout } from '../components/EmailLayout'
import { Banner } from '../components/Banner'

function TrialEndingEmail({ brand, customer, trial, messageOverride, footerNote }: TrialEndingProps) {
  const strings = copy.trialEnding
  const endsAt = formatDate(trial.endsAt) ?? 'sesuai tanggal pada halaman langganan'
  const logo = safeLogoUrl(brand.logoUrl)
  return <EmailLayout brand={brand} preheader={strings.preheader(trial.plan, brand.name)} closing={footerNote}>
    <Section style={{ borderBottom: `4px solid ${brand.brandColor ?? colors.blue}`, paddingBottom: 18, marginBottom: 22 }}>
      <Row>
        <Column style={{ verticalAlign: 'middle' }}>
          {logo && <Img src={logo} alt={`Logo ${brand.name}`} width="90" height="60" style={{ display: 'block', maxWidth: 90, maxHeight: 60, objectFit: 'contain' }} />}
          <Text className="email-ink" style={{ margin: logo ? '8px 0 0' : 0, color: colors.ink, fontSize: 18, lineHeight: '24px', fontWeight: 700 }}>{brand.name}</Text>
        </Column>
        <Column style={{ textAlign: 'right', verticalAlign: 'middle' }}>
          <Text style={{ margin: 0, color: brand.brandColor ?? colors.blue, fontSize: 18, fontWeight: 700 }}>{strings.document}</Text>
        </Column>
      </Row>
    </Section>
    {!messageOverride && <Text className="email-ink" style={{ margin: '0 0 12px', color: colors.ink, fontSize: 14 }}>{copy.shared.greeting(customer.name)}</Text>}
    <Banner tone="info" title={strings.title}>{messageOverride || strings.intro(trial.plan, endsAt, brand.name)}</Banner>
    <Section style={{ marginBottom: 18, padding: '14px 16px', border: `1px solid ${colors.line}`, borderRadius: 12 }}>
      <Row>
        <Column style={{ width: '50%' }}>
          <Text className="email-muted" style={{ margin: '0 0 4px', color: colors.muted, fontSize: 12 }}>{strings.plan}</Text>
          <Text className="email-ink" style={{ margin: 0, color: colors.ink, fontSize: 14, fontWeight: 700 }}>{trial.plan}</Text>
        </Column>
        <Column style={{ width: '50%', textAlign: 'right' }}>
          <Text className="email-muted" style={{ margin: '0 0 4px', color: colors.muted, fontSize: 12 }}>{strings.trialEnds}</Text>
          <Text className="email-ink" style={{ margin: 0, color: colors.ink, fontSize: 14, fontWeight: 700 }}>{endsAt}</Text>
        </Column>
      </Row>
    </Section>
  </EmailLayout>
}

TrialEndingEmail.PreviewProps = {
  brand: { name: 'Kelana Workspace', brandColor: '#3B4EFF' },
  customer: { name: 'Arya Ekananda', email: 'arya@example.com' },
  trial: { plan: 'Profesional Bulanan', endsAt: '2026-10-18T09:00:00+08:00' },
} satisfies TrialEndingProps

export default TrialEndingEmail
