import { useId, useState, type InputHTMLAttributes, type ReactNode } from 'react'
import { Eye, EyeOff } from 'lucide-react'

interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  label: string
  variant?: 'light' | 'dark'
  /** Shown beside the label, e.g. an InfoTip. Not for password fields. */
  aside?: ReactNode
}

const variantClass: Record<'light' | 'dark', { label: string; field: string; toggle: string }> = {
  light: {
    label: 'text-body',
    field: 'doc-field placeholder:text-muted',
    toggle: 'text-muted hover:text-ink focus-visible:text-ink',
  },
  dark: {
    label: 'text-neutral/70',
    field:
      'border-white/10 bg-black/25 text-neutral placeholder:text-neutral/40 focus:border-brand/50 focus:bg-black/35 focus:ring-2 focus:ring-brand/40',
    toggle: 'text-neutral/55 hover:text-neutral focus-visible:text-neutral',
  },
}

const fieldBase = 'mt-1.5 w-full rounded-[8px] border px-3.5 py-2.5 text-[14px] outline-none transition-colors'

export default function Input({
  label,
  id,
  variant = 'light',
  aside,
  className = '',
  type,
  ...props
}: InputProps) {
  const styles = variantClass[variant]
  const generatedId = useId()
  const [visible, setVisible] = useState(false)

  if (type !== 'password' && aside) {
    // An InfoTip or other control beside the label sits outside the <label> element.
    return (
      <div className="block text-left">
        <div className="flex min-h-8 items-center gap-1">
          <label htmlFor={id} className={`text-[13px] font-medium ${styles.label}`}>{label}</label>
          {aside}
        </div>
        <input id={id} type={type} className={`${fieldBase} !mt-0.5 ${styles.field} ${className}`} {...props} />
      </div>
    )
  }

  if (type !== 'password') {
    return (
      <label className="block text-left" htmlFor={id}>
        <span className={`text-[13px] font-medium ${styles.label}`}>{label}</span>
        <input id={id} type={type} className={`${fieldBase} ${styles.field} ${className}`} {...props} />
      </label>
    )
  }

  // Password fields get a show/hide toggle. The button sits beside the input,
  // not inside the <label>, so clicking it never moves focus to the field.
  const inputId = id ?? generatedId
  return (
    <div className="block text-left">
      <label htmlFor={inputId} className={`text-[13px] font-medium ${styles.label}`}>
        {label}
      </label>
      <div className="relative">
        <input
          id={inputId}
          type={visible ? 'text' : 'password'}
          className={`${fieldBase} pr-12 ${styles.field} ${className}`}
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          {...props}
        />
        <button
          type="button"
          onClick={() => setVisible((value) => !value)}
          onMouseDown={(event) => event.preventDefault()}
          aria-label={visible ? 'Sembunyikan password' : 'Tampilkan password'}
          aria-controls={inputId}
          aria-pressed={visible}
          title={visible ? 'Sembunyikan password' : 'Tampilkan password'}
          disabled={props.disabled}
          className={`absolute right-1.5 top-[calc(50%+3px)] flex size-9 -translate-y-1/2 items-center justify-center rounded-[6px] transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand disabled:opacity-40 ${styles.toggle}`}
        >
          {visible ? <EyeOff size={18} aria-hidden="true" /> : <Eye size={18} aria-hidden="true" />}
        </button>
      </div>
    </div>
  )
}
