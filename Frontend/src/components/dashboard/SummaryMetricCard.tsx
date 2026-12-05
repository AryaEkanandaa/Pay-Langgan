import type { ReactNode } from 'react'
import ChartCard from './ChartCard'
import InfoPopover from './InfoPopover'
import { statInfo, type StatInfoKey } from '../../data/statInfo'

/** A business summary chart: ChartCard with the statistic's title and explanation. */
export default function SummaryMetricCard({ statistic, timezone, caption, total, comparison, loading, error, onRetry, children, className = '' }: { statistic: StatInfoKey; timezone: string; caption: string; total: string; comparison?: ReactNode; loading: boolean; error: string | null; onRetry: () => void; children: ReactNode; className?: string }) {
  return (
    <ChartCard
      title={statInfo[statistic].title}
      caption={caption}
      total={total}
      comparison={comparison}
      info={<InfoPopover statistic={statistic} timezone={timezone} />}
      loading={loading}
      error={error}
      onRetry={onRetry}
      className={`min-h-[calc(clamp(240px,22vw,340px)+208px)] ${className}`}
    >
      {children}
    </ChartCard>
  )
}
