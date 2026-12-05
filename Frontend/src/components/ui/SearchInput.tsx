import { Search } from 'lucide-react'
import type { InputHTMLAttributes } from 'react'

interface SearchInputProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type'> {
  /** Accessible name; the placeholder alone is not enough. */
  label: string
  className?: string
}

/** The search field above a list. */
export default function SearchInput({ label, className = 'w-full max-w-xs', ...props }: SearchInputProps) {
  return (
    <div className={`relative ${className}`}>
      <Search size={16} aria-hidden="true" className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-muted" />
      <input
        type="search"
        aria-label={label}
        className="doc-field h-10 w-full rounded-[8px] border pl-10 pr-3.5 text-[14px] text-ink outline-none transition-colors placeholder:text-muted"
        {...props}
      />
    </div>
  )
}
