import { useRef, type KeyboardEvent, type ReactNode } from 'react'

export interface TabItem<T extends string> {
  id: T
  label: ReactNode
}

interface TabsProps<T extends string> {
  items: ReadonlyArray<TabItem<T>>
  value: T
  onChange: (id: T) => void
  /** Accessible name of the tab list. */
  label: string
  /** underline: sections of one page or dialog. segmented: a switch between views or ranges. */
  variant?: 'underline' | 'segmented'
  /** Prefix for the tab ids (`${idPrefix}-${id}`), so a panel can point at its tab. */
  idPrefix?: string
  /** Id of the panel the tabs control. */
  controls?: string
  className?: string
}

const styles = {
  underline: {
    list: 'flex gap-1 overflow-x-auto overflow-y-hidden border-b border-border',
    tab: 'whitespace-nowrap border-b-2 px-3 py-2.5 text-[13px] font-semibold transition-colors',
    on: 'border-brand text-brand dark:text-blue-300',
    off: 'border-transparent text-body hover:text-ink',
  },
  segmented: {
    list: 'inline-flex max-w-full gap-1 overflow-x-auto rounded-[8px] border border-border bg-paper p-1 dark:bg-slate-900/50',
    tab: 'min-h-9 whitespace-nowrap rounded-[6px] px-4 text-[13px] font-semibold transition-colors',
    on: 'bg-brand text-white',
    off: 'text-body hover:bg-brand/10 hover:text-ink',
  },
} as const

/** Accessible tab list with arrow, Home and End keys. */
export default function Tabs<T extends string>({ items, value, onChange, label, variant = 'underline', idPrefix, controls, className = '' }: TabsProps<T>) {
  const refs = useRef<Array<HTMLButtonElement | null>>([])
  const style = styles[variant]

  function onKeyDown(event: KeyboardEvent, index: number) {
    const last = items.length - 1
    const next = event.key === 'ArrowRight' ? (index + 1) % items.length
      : event.key === 'ArrowLeft' ? (index - 1 + items.length) % items.length
      : event.key === 'Home' ? 0
      : event.key === 'End' ? last
      : null
    if (next === null) return
    event.preventDefault()
    onChange(items[next].id)
    refs.current[next]?.focus()
  }

  return (
    <div role="tablist" aria-label={label} className={`${style.list} ${className}`}>
      {items.map((item, index) => {
        const selected = item.id === value
        return (
          <button
            key={item.id}
            ref={(node) => { refs.current[index] = node }}
            id={idPrefix ? `${idPrefix}-${item.id}` : undefined}
            type="button"
            role="tab"
            aria-selected={selected}
            aria-controls={controls}
            tabIndex={selected ? 0 : -1}
            onClick={() => onChange(item.id)}
            onKeyDown={(event) => onKeyDown(event, index)}
            className={`${style.tab} ${selected ? style.on : style.off} focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand`}
          >
            {item.label}
          </button>
        )
      })}
    </div>
  )
}
