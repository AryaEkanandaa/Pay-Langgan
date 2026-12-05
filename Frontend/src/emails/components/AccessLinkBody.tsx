import { Link, Text } from '@react-email/components'
import type { AccessLinkProps } from '../types'
import { copy } from '../lib/i18n'
import { colors } from '../lib/theme'
import { CtaButton } from './CtaButton'
import { Notice } from './Notice'

interface AccessLinkBodyProps extends AccessLinkProps {
  title: string
  intro: string
  cta: string
  ignore: string
}

// Shared body of one-time sign-in emails: button, expiry, warning and a
// plain-text fallback link (the button is hidden for non-https links).
export function AccessLinkBody({ brand, link, expiresInMinutes, title, intro, cta, ignore }: AccessLinkBodyProps) {
  const strings = copy.accessLink
  return <>
    <Text className="email-ink" style={{ margin: '0 0 12px', color: colors.ink, fontSize: 22, lineHeight: '28px', fontWeight: 700 }}>{title}</Text>
    <Text className="email-ink" style={{ margin: 0, color: colors.ink, fontSize: 14, lineHeight: '22px' }}>{intro}</Text>
    <CtaButton href={link} brandColor={brand.brandColor}>{cta}</CtaButton>
    <Text className="email-muted" style={{ margin: '18px 0 0', color: colors.muted, fontSize: 13, lineHeight: '20px' }}>{strings.expiry(expiresInMinutes)}</Text>
    <Notice title={strings.warningTitle}>{`${strings.warning} ${ignore}`}</Notice>
    <Text className="email-muted" style={{ margin: '18px 0 4px', color: colors.muted, fontSize: 12 }}>{strings.fallback}</Text>
    <Text style={{ margin: 0, fontSize: 12, lineHeight: '18px', wordBreak: 'break-all' }}><Link href={link} style={{ color: '#3B4EFF' }}>{link}</Link></Text>
  </>
}
