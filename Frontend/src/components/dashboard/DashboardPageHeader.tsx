interface DashboardPageHeaderProps {
  title: string
  description: string
  /** Spacing below the header; pass "mb-0" when it sits in a row with actions. */
  className?: string
}

export default function DashboardPageHeader({ title, description, className = 'mb-8' }: DashboardPageHeaderProps) {
  return (
    <div className={className}>
      <h1 className="font-display text-[24px] font-bold text-ink">{title}</h1>
      <p className="mt-1 text-[14px] text-body">{description}</p>
    </div>
  )
}
