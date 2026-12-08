import type { ReactNode } from 'react'
import EmptyState from './EmptyState'
import TableSkeleton from './skeletons/TableSkeleton'

export interface DataTableColumn {
  label: string
  align?: 'right'
  /** Keep the heading for screen readers only, e.g. the actions column. */
  hidden?: boolean
}

interface DataTableProps {
  columns: DataTableColumn[]
  loading: boolean
  rowCount: number
  /** Shown when there are no rows: a sentence, or a whole EmptyState. */
  empty: ReactNode
  minWidth?: number
  children: ReactNode
}

/** Every list table: skeleton while the first page loads, an empty state, then the rows in a card. */
export default function DataTable({ columns, loading, rowCount, empty, minWidth = 760, children }: DataTableProps) {
  if (loading && rowCount === 0) return <TableSkeleton columns={columns.map((column) => (column.hidden ? '' : column.label))} />
  if (rowCount === 0) return typeof empty === 'string' ? <EmptyState title={empty} /> : <>{empty}</>
  return (
    <div className="glass overflow-hidden rounded-[12px]" aria-busy={loading}>
      {/* relative: the sr-only heading is absolutely positioned; without a
          positioned ancestor here it escapes the scroll box and widens the page. */}
      <div className="relative overflow-x-auto">
        <table className="w-full text-left text-[13px]" style={{ minWidth }}>
          <thead>
            <tr className="border-b border-white/50">
              {columns.map((column, index) => (
                <th key={`${column.label}-${index}`} className={`px-5 py-3 text-[11px] font-semibold text-muted ${column.align === 'right' ? 'text-right' : ''}`}>
                  {column.hidden ? <span className="sr-only">{column.label}</span> : column.label}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>{children}</tbody>
        </table>
      </div>
    </div>
  )
}

/** Classes for a table cell and row, so hand-written rows match the header. */
export const tableCell = 'px-5 py-4'
export const tableRow = 'border-b border-white/30 last:border-0'
