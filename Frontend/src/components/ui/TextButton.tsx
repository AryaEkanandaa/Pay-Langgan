import type { ButtonHTMLAttributes } from 'react'
import { textButtonClass, type TextButtonTone } from './buttonStyles'
import { READ_ONLY_HINT, useReadOnly } from '../../context/PlatformAccessContext'

interface TextButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  tone?: TextButtonTone
  /** Changes data: disabled while the account is inactive. */
  write?: boolean
}

/** A quiet text action, e.g. "Edit" or "Hapus" in a table row. */
export default function TextButton({ tone = 'brand', className = '', type = 'button', write = false, disabled, title, ...props }: TextButtonProps) {
  const blocked = useReadOnly() && write
  return <button type={type} className={textButtonClass(tone, className)} disabled={disabled || blocked} title={blocked ? READ_ONLY_HINT : title} {...props} />
}
