import type { ButtonHTMLAttributes } from 'react'
import { buttonClass, type ButtonVariant } from './buttonStyles'

interface SubmitButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant
}

/** The app's button. Despite the name it is used for every action, with type="button" when it does not submit. */
export default function SubmitButton({
  variant = 'primary',
  className = '',
  ...props
}: SubmitButtonProps) {
  return <button className={buttonClass(variant, className)} {...props} />
}
