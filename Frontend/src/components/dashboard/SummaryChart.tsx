import { useId } from 'react'
import { Area, AreaChart, CartesianGrid, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { formatCurrency } from '../../lib/format'

export interface SummaryChartPoint {
  date: string
  value: number
  label: string
  /** Value of the matching bucket in the previous period, when compared. */
  previous?: number
  previousLabel?: string
}
const compact = new Intl.NumberFormat('id-ID', { notation: 'compact', maximumFractionDigits: 1 })
export default function SummaryChart({ points, money = false, legend, compare = false }: { points: SummaryChartPoint[]; money?: boolean; legend: string; compare?: boolean }) {
  const id = useId().replace(/:/g, ''), empty = points.every(point => point.value === 0 && !point.previous)
  const showPrevious = compare && points.some(point => point.previous !== undefined)
  const format = (value: number) => money ? formatCurrency(value) : value.toLocaleString('id-ID')
  return <div className="relative flex min-h-0 flex-1 flex-col">
    <div className="summary-chart h-[clamp(240px,22vw,340px)] w-full" aria-label={`${legend}${showPrevious ? ' dibandingkan periode sebelumnya' : ''}, ${money ? 'nominal rupiah' : 'jumlah'}`}>
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={points} accessibilityLayer margin={{ top: 24, right: 12, bottom: 0, left: 0 }}>
          <defs><linearGradient id={id} x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor="#3654ff" stopOpacity={0.2} /><stop offset="100%" stopColor="#3654ff" stopOpacity={0.02} /></linearGradient></defs>
          <CartesianGrid vertical={false} stroke="var(--color-border)" strokeOpacity={0.6} />
          <XAxis dataKey="label" axisLine={false} tickLine={false} minTickGap={24} tick={{ fill: 'var(--color-body)', fontSize: 12 }} />
          <YAxis width={64} axisLine={false} tickLine={false} allowDecimals={false} domain={[0, 'auto']} tickFormatter={(value: number) => compact.format(value)} tick={{ fill: 'var(--color-body)', fontSize: 12 }} />
          <Tooltip contentStyle={{ backgroundColor: 'var(--summary-tooltip-bg)', borderColor: 'var(--summary-tooltip-border)', borderRadius: 12, color: 'var(--summary-tooltip-text)' }} labelStyle={{ color: 'var(--summary-tooltip-text)' }}
            formatter={(value, _name, item) => {
              const point = item?.payload as SummaryChartPoint | undefined
              if (item?.dataKey === 'previous') return [format(Number(value)), `Periode sebelumnya${point?.previousLabel ? ` (${point.previousLabel})` : ''}`]
              return [format(Number(value)), showPrevious ? `${legend} (periode ini)` : legend]
            }} />
          <Area type="monotone" dataKey="value" name={legend} stroke="#3654ff" strokeWidth={2} fill={`url(#${id})`} dot={points.length === 1} isAnimationActive={false} />
          {showPrevious && <Line type="monotone" dataKey="previous" name="Periode sebelumnya" stroke="var(--color-body)" strokeOpacity={0.75} strokeWidth={1.25} strokeDasharray="4 4" dot={false} activeDot={{ r: 3 }} isAnimationActive={false} />}
        </AreaChart>
      </ResponsiveContainer>
    </div>
    {empty && <p className="pointer-events-none absolute inset-x-0 top-1/2 text-center text-sm text-body">Belum ada data pada rentang ini</p>}
    <div className="mt-3 flex flex-wrap items-center justify-center gap-x-5 gap-y-1 text-xs text-body">
      <span className="flex items-center gap-2"><span className="h-0.5 w-4 bg-brand" aria-hidden="true" />{legend}{money ? ' (Rupiah)' : ''}</span>
      {showPrevious && <span className="flex items-center gap-2"><span className="w-4 border-t border-dashed border-current opacity-80" aria-hidden="true" />Periode sebelumnya</span>}
    </div>
  </div>
}
