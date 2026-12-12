import { useEffect, useId, useRef, type MouseEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Link } from 'react-router-dom'
import { motion, useIsPresent } from 'motion/react'
import { ArrowRight, Check, X } from 'lucide-react'
import { ease } from './motion'

// One dialog can still be playing its exit while the next one opens, so the
// scroll lock is counted instead of saved and restored per dialog.
let scrollLocks = 0

function lockScroll() {
  scrollLocks += 1
  document.body.style.overflow = 'hidden'
}

function unlockScroll() {
  scrollLocks = Math.max(0, scrollLocks - 1)
  if (scrollLocks === 0) document.body.style.overflow = ''
}

export interface FeatureDetail {
  title: string
  body: string
  /** A second picture that only appears in the opened panel. */
  extra: ReactNode
  points: Array<{ title: string; body: string }>
}

/**
 * A bento tile opened up: it grows out of the tile (shared layoutId). Top to
 * bottom: title and description, two pictures (a new one, and the tile's own
 * screen shown whole instead of cut by the edge), the benefits, then actions.
 * Focus stays inside while it is open and returns to the tile's button after.
 */
export default function FeatureDialog({
  layoutId,
  detail,
  tint,
  art,
  onClose,
}: {
  layoutId: string
  detail: FeatureDetail
  tint: string
  art: ReactNode
  onClose: () => void
}) {
  const titleId = useId()
  const bodyId = useId()
  const panelRef = useRef<HTMLDivElement>(null)
  const closeRef = useRef<HTMLButtonElement>(null)
  // False while the exit animation plays: the lock, keys and focus are
  // released at once so the page is usable while the panel shrinks away.
  const isPresent = useIsPresent()

  useEffect(() => {
    if (!isPresent) return
    const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
    lockScroll()
    closeRef.current?.focus({ preventScroll: true })

    function handleKey(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.preventDefault()
        onClose()
        return
      }
      if (event.key !== 'Tab') return
      const focusables = panelRef.current?.querySelectorAll<HTMLElement>('button, a[href]')
      if (!focusables?.length) return
      const first = focusables[0]
      const last = focusables[focusables.length - 1]
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault()
        first.focus()
      }
    }

    document.addEventListener('keydown', handleKey)
    return () => {
      document.removeEventListener('keydown', handleKey)
      unlockScroll()
      previousFocus?.focus({ preventScroll: true })
    }
  }, [isPresent, onClose])

  function goToPricing(event: MouseEvent<HTMLAnchorElement>) {
    event.preventDefault()
    onClose()
    // Wait for the scroll lock to lift before moving the page.
    window.requestAnimationFrame(() => document.getElementById('harga')?.scrollIntoView({ behavior: 'smooth' }))
  }

  const fade = {
    initial: { opacity: 0 },
    animate: { opacity: 1, transition: { duration: 0.25, delay: 0.15 } },
    exit: { opacity: 0, transition: { duration: 0.1 } },
  }

  return createPortal(
    // The portal leaves .lp, so the wrapper carries the landing tokens again.
    <div className="lp lp-detail-root">
      <motion.div
        className="lp-detail-backdrop"
        onClick={onClose}
        initial={{ opacity: 0 }}
        animate={{ opacity: 1 }}
        exit={{ opacity: 0 }}
        transition={{ duration: 0.2 }}
      />
      <motion.div
        ref={panelRef}
        layoutId={layoutId}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={bodyId}
        className="lp-detail"
        style={{ borderRadius: 12 }}
        transition={{ duration: 0.4, ease }}
      >
        <motion.div className="lp-detail-inner" {...fade}>
          <button ref={closeRef} type="button" className="lp-detail-close" onClick={onClose} aria-label="Tutup">
            <X size={18} aria-hidden="true" />
          </button>

          <div className="lp-detail-head">
            <h2 id={titleId} className="lp-detail-title">
              {detail.title}
            </h2>
            <p id={bodyId} className="lp-body">
              {detail.body}
            </p>
          </div>

          <div className="lp-detail-media" aria-hidden="true">
            <div className={`lp-detail-pic ${tint}`}>{detail.extra}</div>
            <div className={`lp-detail-pic is-float ${tint === 'is-slate' ? '' : 'is-slate'}`}>{art}</div>
          </div>

          <ul className="lp-detail-points">
            {detail.points.map((point) => (
              <li key={point.title}>
                <Check size={16} strokeWidth={2.5} aria-hidden="true" />
                <span>
                  <strong>{point.title}</strong>
                  {point.body}
                </span>
              </li>
            ))}
          </ul>

          <div className="lp-detail-actions">
            <Link to="/register" className="lp-btn is-primary">
              Daftarkan bisnis <ArrowRight size={17} aria-hidden="true" />
            </Link>
            <a href="#harga" className="lp-btn is-ghost" onClick={goToPricing}>
              Lihat harga
            </a>
          </div>
        </motion.div>
      </motion.div>
    </div>,
    document.body,
  )
}
