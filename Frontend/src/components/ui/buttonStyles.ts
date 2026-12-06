export type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'dangerOutline'

export const buttonBaseClass =
  'inline-flex h-10 items-center justify-center gap-2 rounded-[8px] px-5 text-[14px] font-semibold leading-[1.2] transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand disabled:cursor-not-allowed disabled:opacity-60'

export const buttonVariantClass: Record<ButtonVariant, string> = {
  primary: 'bg-brand text-neutral hover:bg-brand-dark',
  secondary: 'doc-surface doc-line border text-ink hover:bg-canvas dark:hover:bg-white/10',
  danger: 'bg-void text-neutral hover:bg-[#8f1e18]',
  dangerOutline: 'border border-void/40 text-void hover:bg-void/5 dark:text-red-300 dark:hover:bg-red-500/10',
}

/** Classes for anything that should look like a button, e.g. a router Link. */
export function buttonClass(variant: ButtonVariant = 'primary', className = '') {
  return `${buttonBaseClass} ${buttonVariantClass[variant]} ${className}`
}

export type TextButtonTone = 'brand' | 'danger' | 'warning' | 'ink'

const textToneClass: Record<TextButtonTone, string> = {
  brand: 'text-brand dark:text-blue-300',
  danger: 'text-void dark:text-red-300',
  warning: 'text-waiting dark:text-amber-300',
  ink: 'text-ink hover:text-brand',
}

/** A quiet action inside a table row or a card: "Edit", "Hapus", "Lihat". */
export function textButtonClass(tone: TextButtonTone = 'brand', className = '') {
  return `text-[13px] font-semibold hover:underline disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand ${textToneClass[tone]} ${className}`
}
