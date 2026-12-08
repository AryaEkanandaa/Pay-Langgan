import type { ButtonHTMLAttributes } from 'react'
import { READ_ONLY_HINT, useReadOnly } from '../../context/PlatformAccessContext'

/**
 * A plain button that changes data: disabled, with the reason as its title,
 * while the business's PayLanggan account is inactive.
 */
export default function WriteButton({ disabled, title, type = 'button', ...props }: ButtonHTMLAttributes<HTMLButtonElement>) {
  const blocked = useReadOnly()
  return <button type={type} disabled={disabled || blocked} title={blocked ? READ_ONLY_HINT : title} {...props} />
}
