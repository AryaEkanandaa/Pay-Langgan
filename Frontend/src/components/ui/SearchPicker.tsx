import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { X } from 'lucide-react'

interface PickerItem {
  key: string
  primary: string
  secondary?: string
}

interface SearchPickerProps<T> {
  id: string
  label: string
  placeholder: string
  selected: T | null
  toItem: (item: T) => PickerItem
  /** Called with the typed text; returns matching items from the server. */
  search: (query: string, signal: AbortSignal) => Promise<T[]>
  onSelect: (item: T | null) => void
  emptyText: string
}

/** One field to search and pick a record, instead of a search box plus a dropdown. */
export default function SearchPicker<T>({ id, label, placeholder, selected, toItem, search, onSelect, emptyText }: SearchPickerProps<T>) {
  const listID = useId()
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const [results, setResults] = useState<T[]>([])
  const [loading, setLoading] = useState(false)
  const [active, setActive] = useState(0)
  const rootRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (!open) return
    const controller = new AbortController()
    const timer = window.setTimeout(() => {
      setLoading(true)
      search(query.trim(), controller.signal)
        .then((items) => { setResults(items); setActive(0) })
        .catch(() => { if (!controller.signal.aborted) setResults([]) })
        .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    }, 200)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [open, query, search])

  useEffect(() => {
    function outside(event: MouseEvent) {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', outside)
    return () => document.removeEventListener('mousedown', outside)
  }, [])

  function choose(item: T) {
    onSelect(item)
    setQuery('')
    setOpen(false)
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'ArrowDown') { event.preventDefault(); setOpen(true); setActive((i) => Math.min(i + 1, Math.max(results.length - 1, 0))) }
    else if (event.key === 'ArrowUp') { event.preventDefault(); setActive((i) => Math.max(i - 1, 0)) }
    else if (event.key === 'Enter' && open && results[active]) { event.preventDefault(); choose(results[active]) }
    else if (event.key === 'Escape' && open) { event.stopPropagation(); setOpen(false) }
  }

  const chosen = selected ? toItem(selected) : null

  return (
    <div ref={rootRef} className="relative">
      <label htmlFor={id} className="sr-only">{label}</label>
      {chosen ? (
        <div className="doc-field flex min-h-[42px] items-center justify-between gap-3 rounded-[8px] px-3.5 py-2">
          <span className="min-w-0">
            <span className="block truncate text-[14px] font-semibold text-ink">{chosen.primary}</span>
            {chosen.secondary && <span className="block truncate text-[12px] text-body">{chosen.secondary}</span>}
          </span>
          <button
            type="button"
            onClick={() => { onSelect(null); window.setTimeout(() => inputRef.current?.focus(), 0) }}
            aria-label={`Ganti ${label.toLowerCase()}`}
            className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[6px] text-body hover:bg-canvas hover:text-ink focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand"
          >
            <X size={15} />
          </button>
        </div>
      ) : (
        <input
          ref={inputRef}
          id={id}
          type="search"
          role="combobox"
          aria-expanded={open}
          aria-controls={listID}
          aria-autocomplete="list"
          autoComplete="off"
          placeholder={placeholder}
          value={query}
          onFocus={() => setOpen(true)}
          onChange={(event) => { setQuery(event.target.value); setOpen(true) }}
          onKeyDown={onKeyDown}
          className="doc-field w-full rounded-[8px] px-3.5 py-2.5 text-[14px] placeholder:text-muted"
        />
      )}
      {open && !chosen && (
        <ul id={listID} role="listbox" className="doc-surface doc-line absolute left-0 right-0 top-[calc(100%+6px)] z-50 max-h-64 overflow-y-auto rounded-[8px] border p-1 shadow-[0_12px_28px_-14px_rgba(28,36,48,0.45)]">
          {loading && results.length === 0 ? (
            <li className="px-3 py-2 text-[13px] text-body">Mencari…</li>
          ) : results.length === 0 ? (
            <li className="px-3 py-2 text-[13px] text-body">{emptyText}</li>
          ) : results.map((result, index) => {
            const item = toItem(result)
            return (
              <li
                key={item.key}
                role="option"
                aria-selected={index === active}
                onMouseDown={(event) => { event.preventDefault(); choose(result) }}
                onMouseEnter={() => setActive(index)}
                className={`cursor-pointer rounded-[6px] px-3 py-2 ${index === active ? 'bg-canvas' : ''}`}
              >
                <span className="block text-[14px] text-ink">{item.primary}</span>
                {item.secondary && <span className="block text-[12px] text-body">{item.secondary}</span>}
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
