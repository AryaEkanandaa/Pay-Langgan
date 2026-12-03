import { Minus, TrendingDown, TrendingUp } from 'lucide-react'
import { changeText, changeTone } from '../../lib/dashboardCompare'

const toneClass = {
  good: 'text-paid dark:text-emerald-300',
  bad: 'text-void dark:text-red-300',
  neutral: 'text-body',
  none: 'text-body',
}

/** Change against the previous period. Green is good: for lower-is-better metrics, a drop is green. */
export default function ComparisonNote({ change, inverse = false, className = '' }: { change: number | null; inverse?: boolean; className?: string }) {
  const tone = changeTone(change, inverse)
  const Icon = tone === 'none' || change === 0 ? Minus : (change ?? 0) > 0 ? TrendingUp : TrendingDown
  return <p className={`flex items-center gap-1.5 text-xs font-medium leading-5 ${toneClass[tone]} ${className}`}>
    <Icon size={14} aria-hidden="true" className="shrink-0" />
    <span>{changeText(change)}{tone === 'good' ? <span className="sr-only"> (membaik)</span> : tone === 'bad' ? <span className="sr-only"> (memburuk)</span> : null}</span>
  </p>
}
