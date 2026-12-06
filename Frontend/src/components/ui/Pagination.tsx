interface PaginationProps {
  page: number
  totalPages: number
  /** Total rows, shown as "(12 pelanggan)" when given with a noun. */
  total?: number
  noun?: string
  onPage: (page: number) => void
  disabled?: boolean
  className?: string
}

const button = 'glass rounded-[8px] px-4 py-1.5 font-medium text-ink transition-colors hover:bg-canvas disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-brand dark:hover:bg-white/10'

/** Previous / next pager under every paged list. Hidden when there is one page. */
export default function Pagination({ page, totalPages, total, noun, onPage, disabled = false, className = 'mt-4' }: PaginationProps) {
  if (totalPages <= 1) return null
  return (
    <nav aria-label="Navigasi halaman" className={`flex flex-wrap items-center justify-between gap-3 text-[13px] text-body ${className}`}>
      <span>
        Halaman {page} dari {totalPages}
        {total !== undefined && noun && ` (${total.toLocaleString('id-ID')} ${noun})`}
      </span>
      <div className="flex gap-2">
        <button type="button" onClick={() => onPage(Math.max(1, page - 1))} disabled={disabled || page <= 1} className={button}>Sebelumnya</button>
        <button type="button" onClick={() => onPage(Math.min(totalPages, page + 1))} disabled={disabled || page >= totalPages} className={button}>Berikutnya</button>
      </div>
    </nav>
  )
}
