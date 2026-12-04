import type { ReactNode } from 'react'
import TableSkeleton from '../ui/skeletons/TableSkeleton'

interface AdminTableProps {
  columns: Array<{ label: string; align?: 'right' }>
  loading: boolean
  empty: string
  rowCount: number
  minWidth?: number
  children: ReactNode
}

/** The console's table: skeleton while the first page loads, then a glass card. */
export default function AdminTable({ columns, loading, empty, rowCount, minWidth = 760, children }: AdminTableProps) {
  if (loading && rowCount === 0) return <TableSkeleton columns={columns.map((column) => column.label)} />
  if (rowCount === 0) {
    return (
      <div className="glass flex min-h-[160px] items-center justify-center rounded-2xl px-6 text-center">
        <p className="text-[14px] font-medium text-body">{empty}</p>
      </div>
    )
  }
  return (
    <div className="glass overflow-hidden rounded-2xl" aria-busy={loading}>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-[13px]" style={{ minWidth }}>
          <thead className="border-b border-white/40 text-body">
            <tr>
              {columns.map((column, index) => (
                <th key={`${column.label}-${index}`} className={`px-5 py-4 font-semibold ${column.align === 'right' ? 'text-right' : ''}`}>{column.label}</th>
              ))}
            </tr>
          </thead>
          <tbody>{children}</tbody>
        </table>
      </div>
    </div>
  )
}

export const cell = 'px-5 py-4'
export const row = 'border-b border-white/30 last:border-0'

export function Pager({ page, totalPages, total, noun, onPage }: { page: number; totalPages: number; total: number; noun: string; onPage: (page: number) => void }) {
  if (totalPages <= 1) return null
  const button = 'glass rounded-[8px] px-4 py-1.5 font-medium text-ink disabled:cursor-not-allowed disabled:opacity-50'
  return (
    <div className="mt-4 flex items-center justify-between text-[13px] text-body">
      <span>Halaman {page} dari {totalPages} ({total.toLocaleString('id-ID')} {noun})</span>
      <div className="flex gap-2">
        <button type="button" onClick={() => onPage(Math.max(1, page - 1))} disabled={page <= 1} className={button}>Sebelumnya</button>
        <button type="button" onClick={() => onPage(Math.min(totalPages, page + 1))} disabled={page >= totalPages} className={button}>Berikutnya</button>
      </div>
    </div>
  )
}

export function formatDate(value: string | null | undefined, withTime = false) {
  if (!value) return '—'
  return new Date(value).toLocaleString('id-ID', withTime ? { dateStyle: 'medium', timeStyle: 'short' } : { dateStyle: 'medium' })
}
