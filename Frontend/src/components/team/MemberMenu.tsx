import { useEffect, useId, useRef, useState } from 'react'
import { MoreHorizontal, ShieldOff, UserCog } from 'lucide-react'
import WriteButton from '../ui/WriteButton'

export type MemberAction = 'role' | 'revoke'

interface MemberMenuProps { memberName: string; onSelect: (action: MemberAction) => void }

const MENU_WIDTH = 176

/**
 * Per-member actions. The list is positioned with `fixed` because the member
 * grid scrolls horizontally and would clip an absolutely positioned menu.
 */
export default function MemberMenu({ memberName, onSelect }: MemberMenuProps) {
  const [position, setPosition] = useState<{ top: number; left: number } | null>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
  const menuId = useId()
  const open = position !== null

  useEffect(() => {
    if (!open) return
    listRef.current?.querySelector<HTMLButtonElement>('button')?.focus()
    const close = () => setPosition(null)
    const onPointer = (event: MouseEvent) => {
      const target = event.target as Node
      if (!listRef.current?.contains(target) && !buttonRef.current?.contains(target)) close()
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') { event.stopPropagation(); close(); buttonRef.current?.focus() }
    }
    document.addEventListener('mousedown', onPointer)
    document.addEventListener('keydown', onKey, true)
    window.addEventListener('resize', close)
    window.addEventListener('scroll', close, true)
    return () => {
      document.removeEventListener('mousedown', onPointer)
      document.removeEventListener('keydown', onKey, true)
      window.removeEventListener('resize', close)
      window.removeEventListener('scroll', close, true)
    }
  }, [open])

  function toggle() {
    if (open) { setPosition(null); return }
    const rect = buttonRef.current?.getBoundingClientRect()
    if (!rect) return
    const left = Math.max(16, Math.min(rect.right - MENU_WIDTH, window.innerWidth - MENU_WIDTH - 16))
    setPosition({ top: rect.bottom + 6, left })
  }

  function choose(action: MemberAction) {
    setPosition(null)
    onSelect(action)
  }

  return <>
    <button ref={buttonRef} type="button" onClick={toggle} aria-haspopup="menu" aria-expanded={open} aria-controls={open ? menuId : undefined} aria-label={`Kelola ${memberName}`} className="flex size-8 shrink-0 items-center justify-center rounded-[8px] text-body transition-colors hover:bg-canvas hover:text-ink focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand dark:hover:bg-white/10">
      <MoreHorizontal size={18} aria-hidden="true" />
    </button>
    {position && <div ref={listRef} id={menuId} role="menu" aria-label={`Kelola ${memberName}`} style={{ top: position.top, left: position.left, width: MENU_WIDTH }} className="doc-surface doc-line fixed z-[60] rounded-[8px] border p-1 shadow-[0_12px_28px_-14px_rgba(28,36,48,0.45)]">
      <WriteButton type="button" role="menuitem" onClick={() => choose('role')} className="flex w-full items-center gap-2 rounded-[6px] px-3 py-2 text-left text-[13px] text-ink transition-colors hover:bg-canvas focus-visible:bg-canvas focus-visible:outline-none dark:hover:bg-white/10 dark:focus-visible:bg-white/10"><UserCog size={15} aria-hidden="true" />Ubah peran</WriteButton>
      <WriteButton type="button" role="menuitem" onClick={() => choose('revoke')} className="flex w-full items-center gap-2 rounded-[6px] px-3 py-2 text-left text-[13px] text-void transition-colors hover:bg-canvas focus-visible:bg-canvas focus-visible:outline-none dark:text-red-300 dark:hover:bg-white/10 dark:focus-visible:bg-white/10"><ShieldOff size={15} aria-hidden="true" />Cabut akses</WriteButton>
    </div>}
  </>
}
