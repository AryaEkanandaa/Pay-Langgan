interface SwitchProps {
  checked: boolean
  onChange: (checked: boolean) => void
  /** Accessible name of the setting. */
  label: string
  disabled?: boolean
  /** Text beside the track; defaults to Aktif / Nonaktif. */
  stateLabel?: string
}

/** An on/off setting. */
export default function Switch({ checked, onChange, label, disabled = false, stateLabel }: SwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className="inline-flex h-10 items-center gap-3 rounded-[8px] px-1 text-[14px] font-semibold text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand disabled:cursor-not-allowed disabled:opacity-50"
    >
      <span className={`relative h-6 w-11 rounded-full transition-colors ${checked ? 'bg-brand' : 'bg-slate-400 dark:bg-slate-600'}`}>
        <span className={`absolute left-1 top-1 size-4 rounded-full bg-white transition-transform motion-reduce:transition-none ${checked ? 'translate-x-5' : ''}`} />
      </span>
      {stateLabel ?? (checked ? 'Aktif' : 'Nonaktif')}
    </button>
  )
}
