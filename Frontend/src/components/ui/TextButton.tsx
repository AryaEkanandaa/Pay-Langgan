import type { ButtonHTMLAttributes } from 'react'
import { textButtonClass, type TextButtonTone } from './buttonStyles'

interface TextButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  tone?: TextButtonTone
}

/** A quiet text action, e.g. "Edit" or "Hapus" in a table row. */
export default function TextButton({ tone = 'brand', className = '', type = 'button', ...props }: TextButtonProps) {
  return <button type={type} className={textButtonClass(tone, className)} {...props} />
}
