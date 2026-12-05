interface ErrorMessageProps {
  message: string | null | undefined
  className?: string
}

/** A failed load or action, announced to screen readers. Renders nothing without a message. */
export default function ErrorMessage({ message, className = '' }: ErrorMessageProps) {
  if (!message) return null
  return <p role="alert" className={`text-[13px] text-red-600 dark:text-red-300 ${className}`}>{message}</p>
}

/** A confirmation after an action, e.g. "Langganan dibuat". Renders nothing without a message. */
export function SuccessMessage({ message, className = '' }: ErrorMessageProps) {
  if (!message) return null
  return <p role="status" className={`text-[13px] text-emerald-700 dark:text-emerald-300 ${className}`}>{message}</p>
}
