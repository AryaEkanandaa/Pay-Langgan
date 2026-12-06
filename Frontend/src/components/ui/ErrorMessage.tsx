interface ErrorMessageProps {
  message: string | null | undefined
  className?: string
}

/** A failed load or action, announced to screen readers. Renders nothing without a message. */
export default function ErrorMessage({ message, className = '' }: ErrorMessageProps) {
  if (!message) return null
  return <p role="alert" className={`text-[13px] text-red-600 dark:text-red-300 ${className}`}>{message}</p>
}

/** Something the user should know after an action, e.g. a change waiting for approval. Renders nothing without a message. */
export function NoticeMessage({ message, className = '' }: ErrorMessageProps) {
  if (!message) return null
  return (
    <p role="status" className={`rounded-[8px] border border-amber-300/70 bg-amber-50 px-3 py-2 text-[13px] text-ink dark:border-amber-300/30 dark:bg-amber-400/10 ${className}`}>
      {message}
    </p>
  )
}

/** A confirmation after an action, e.g. "Langganan dibuat". Renders nothing without a message. */
export function SuccessMessage({ message, className = '' }: ErrorMessageProps) {
  if (!message) return null
  return <p role="status" className={`text-[13px] text-emerald-700 dark:text-emerald-300 ${className}`}>{message}</p>
}
