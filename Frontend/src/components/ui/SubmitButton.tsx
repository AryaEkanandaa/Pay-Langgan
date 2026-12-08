import type { ButtonHTMLAttributes } from 'react'
import { buttonClass, type ButtonVariant } from './buttonStyles'
import { READ_ONLY_HINT, useReadOnly } from '../../context/PlatformAccessContext'

interface SubmitButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant
  /** Changes data: disabled while the account is inactive. A submit button counts as one unless allowInactive is set. */
  write?: boolean
  /** Still works while the account is inactive (paying PayLanggan, logging out). */
  allowInactive?: boolean
}

/** The app's button. Despite the name it is used for every action, with type="button" when it does not submit. */
export default function SubmitButton({
  variant = 'primary',
  className = '',
  write,
  allowInactive = false,
  disabled,
  title,
  ...props
}: SubmitButtonProps) {
  const readOnly = useReadOnly()
  const blocked = readOnly && !allowInactive && (write ?? props.type === 'submit')
  return <button className={buttonClass(variant, className)} disabled={disabled || blocked} title={blocked ? READ_ONLY_HINT : title} {...props} />
}
