import { useState } from 'react'
import CodeBlock from '../ui/CodeBlock'
import Tabs from '../ui/Tabs'
import { isHexColor, safeColor, type ButtonVariant, type SnippetPlatform } from '../../lib/embedSnippets'
import { colorVars } from './EmbedPreview'

export const platformTabs = [{ id: 'html', label: 'HTML' }, { id: 'react', label: 'React' }, { id: 'wordpress', label: 'WordPress' }] as const

export function ColorField({ id, label, value, onChange }: { id: string; label: string; value: string; onChange: (value: string) => void }) {
  const [draft, setDraft] = useState<string | null>(null)
  const text = draft ?? value
  return <div>
    <label htmlFor={`${id}-hex`} className="text-[13px] font-medium text-body">{label}</label>
    <div className="mt-1.5 flex items-center gap-2">
      <input type="color" aria-label={`${label}, pemilih warna`} value={safeColor(value)} onChange={(event) => { setDraft(null); onChange(event.target.value) }}
        className="h-[42px] w-12 shrink-0 cursor-pointer rounded-[8px] border border-border bg-transparent p-1" />
      <input id={`${id}-hex`} value={text} maxLength={7} spellCheck={false} autoComplete="off"
        onChange={(event) => { const next = event.target.value.trim(); setDraft(next); if (isHexColor(next)) onChange(next.toLowerCase()) }}
        onBlur={() => setDraft(null)} aria-invalid={draft !== null && !isHexColor(draft)}
        className="doc-field w-full min-w-0 rounded-[8px] border px-3.5 py-2.5 font-mono text-[14px] outline-none transition-colors" />
    </div>
    {draft !== null && !isHexColor(draft) && <p className="mt-1 text-[12px] text-red-600 dark:text-red-300">Gunakan format hex, misalnya #3155f5.</p>}
  </div>
}

export function SnippetView({ platform, onPlatform, code, language, note, label, idPrefix }: {
  platform: SnippetPlatform; onPlatform: (value: SnippetPlatform) => void; code: string; language: string; note: string; label: string; idPrefix: string
}) {
  return <div className="space-y-3">
    <Tabs items={platformTabs} value={platform} onChange={onPlatform} label={`Platform ${label}`} variant="segmented" idPrefix={idPrefix} />
    <p className="max-w-[75ch] text-[13px] leading-5 text-body">{note}</p>
    <CodeBlock code={code} language={language} label={label} />
  </div>
}

const variantOptions: ReadonlyArray<{ id: ButtonVariant; label: string }> = [
  { id: 'polos', label: 'Polos' },
  { id: 'solid', label: 'Solid' },
  { id: 'outline', label: 'Garis' },
]

/** Radio cards for the button style, each with a small sample on a white "website" strip. */
export function VariantPicker({ value, color, onChange }: { value: ButtonVariant; color: string; onChange: (value: ButtonVariant) => void }) {
  return <div role="radiogroup" aria-label="Gaya tombol" className="grid grid-cols-3 gap-2">
    {variantOptions.map((option) => {
      const checked = value === option.id
      const sample = option.id === 'polos'
        ? 'border border-slate-300 bg-slate-100 text-slate-700'
        : option.id === 'solid' ? 'border-2 border-[var(--pl-color)] bg-[var(--pl-color)] text-[var(--pl-on-color)]' : 'border-2 border-[var(--pl-color)] text-[var(--pl-color)]'
      return <label key={option.id} className={`flex cursor-pointer flex-col gap-2 rounded-[8px] border p-2 transition-colors focus-within:outline focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-brand ${checked ? 'border-brand bg-brand/10 dark:border-blue-400 dark:bg-blue-400/10' : 'doc-line hover:bg-canvas'}`}>
        <input type="radio" name="embed-button-variant" value={option.id} checked={checked} onChange={() => onChange(option.id)} className="sr-only" />
        <span aria-hidden="true" style={colorVars(color)} className="flex h-11 items-center justify-center rounded-[6px] bg-white px-2">
          <span className={`inline-flex h-7 w-full max-w-24 items-center justify-center rounded-[6px] text-[12px] font-semibold ${sample}`}>Langganan</span>
        </span>
        <span className={`px-1 text-[13px] font-semibold ${checked ? 'text-brand dark:text-blue-300' : 'text-ink'}`}>{option.label}</span>
      </label>
    })}
  </div>
}
