import InfoTip from '../ui/InfoTip'
import { statInfo, type StatInfoKey } from '../../data/statInfo'

export default function InfoPopover({ statistic, timezone }: { statistic: StatInfoKey; timezone: string }) {
  const info = statInfo[statistic]
  return <InfoTip label={info.title}>
    <p className="font-semibold text-ink">{info.title}</p><p className="mt-2">{info.definition}</p><div className="my-3 border-t border-slate-200 dark:border-slate-600" /><p className="font-semibold">Dihitung dari:</p><p>{info.calculation}</p><p className="mt-3 text-xs">{'note' in info ? info.note : <>Zona waktu: {statistic === 'yearly' ? 'UTC (tahun kalender)' : timezone}. {info.filtered ? 'Mengikuti filter rentang.' : 'Tidak terpengaruh filter rentang.'}</>}</p>
  </InfoTip>
}
