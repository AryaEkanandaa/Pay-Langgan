import { useId, type TextareaHTMLAttributes } from 'react'

interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  label: string
  /** Shown after the label, e.g. "(opsional)". */
  hint?: string
  /** Validation message under the field. */
  error?: string | null
}

/** Multi-line field with the same look as Input. */
export default function Textarea({ label, hint, error, className = '', rows = 3, id, ...props }: TextareaProps) {
  const generatedId = useId()
  const fieldId = id ?? generatedId
  const errorId = `${fieldId}-error`
  return (
    <div className="text-left">
      <label htmlFor={fieldId} className="text-[13px] font-medium text-body">
        {label}
        {hint && <span className="font-normal text-muted"> {hint}</span>}
      </label>
      <textarea
        id={fieldId}
        rows={rows}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? errorId : undefined}
        className={`doc-field mt-1.5 block w-full rounded-[8px] border px-3.5 py-2.5 text-[14px] text-ink outline-none transition-colors placeholder:text-muted ${className}`}
        {...props}
      />
      {error && <p id={errorId} className="mt-1.5 text-[12px] text-void dark:text-red-300">{error}</p>}
    </div>
  )
}
