export type ButtonVariant = 'primary' | 'secondary' | 'danger'

export const buttonBaseClass =
  'inline-flex h-10 items-center justify-center rounded-[8px] px-5 text-[14px] font-semibold leading-[1.2] transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand disabled:cursor-not-allowed disabled:opacity-60'

export const buttonVariantClass: Record<ButtonVariant, string> = {
  primary: 'bg-brand text-neutral hover:bg-brand-dark',
  secondary: 'doc-surface doc-line border text-ink hover:bg-canvas',
  danger: 'bg-void text-neutral hover:bg-[#8f1e18]',
}
