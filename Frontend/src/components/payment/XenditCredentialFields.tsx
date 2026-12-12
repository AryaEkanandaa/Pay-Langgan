import type { ChangeEvent } from 'react'
import Input from '../ui/Input'

interface XenditCredentialFieldsProps {
  secret: string
  callback: string
  onSecret: (event: ChangeEvent<HTMLInputElement>) => void
  onCallback: (event: ChangeEvent<HTMLInputElement>) => void
  showSecrets: boolean
  disabled: boolean
}

/** Secret API Key and Webhook Verification Token of a Xendit account. */
export default function XenditCredentialFields({ secret, callback, onSecret, onCallback, showSecrets, disabled }: XenditCredentialFieldsProps) {
  const fieldType = showSecrets ? 'text' : 'password'
  return <>
    <Input id="xendit-secret" label="Secret API Key" type={fieldType} autoComplete="new-password" value={secret} onChange={onSecret} disabled={disabled} required />
    <p className="!mt-1 text-[11px] leading-relaxed text-body">Ambil dari Settings / Developers / API Keys di dashboard Xendit.</p>
    <Input id="xendit-callback" label="Webhook Verification Token" type={fieldType} autoComplete="new-password" value={callback} onChange={onCallback} disabled={disabled} required />
    <p className="!mt-1 text-[11px] leading-relaxed text-body">Gunakan verification token dari pengaturan webhook akun Xendit.</p>
  </>
}
