import { useEffect } from 'react'
import { animate } from 'motion/react'
import { snapTarget, type SnapStop } from '../../lib/landingSnap'

/** Snapping only runs where every section fits a screen; phones scroll freely. */
const WIDE_SCREEN = '(min-width: 1024px) and (min-height: 640px)'
/** A pause this long between wheel events starts a new gesture. */
const GESTURE_GAP_MS = 120
/** Fast start, gentle landing: the page reacts at once. */
const EASE = [0.22, 1, 0.36, 1] as const
const DURATION = 0.5

function readStops(): SnapStop[] {
  return [...document.querySelectorAll<HTMLElement>('.lp-snap, .lp-how-snap')].map((element) => {
    const rect = element.getBoundingClientRect()
    return { top: Math.round(rect.top + window.scrollY), bottom: Math.round(rect.bottom + window.scrollY) }
  })
}

function isTyping(target: EventTarget | null) {
  if (!(target instanceof HTMLElement)) return false
  return target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)
}

/**
 * One wheel gesture or key press moves the landing page exactly one section
 * (or one how-it-works step), with a short eased scroll. Elements marked
 * `.lp-snap` and `.lp-how-snap` are the stops. A new gesture while the page
 * is still moving continues from where it is heading, so quick scrolling
 * never feels held back.
 */
export default function useSectionSnap() {
  useEffect(() => {
    const wide = window.matchMedia(WIDE_SCREEN)
    const reduce = window.matchMedia('(prefers-reduced-motion: reduce)')
    let lastWheel = 0
    let lastDelta = 0
    let heading: number | null = null
    let controls: ReturnType<typeof animate> | null = null

    const go = (direction: 1 | -1) => {
      const from = heading ?? window.scrollY
      const target = snapTarget(readStops(), from, direction, window.innerHeight)
      if (target === null || target === heading) return
      controls?.stop()
      heading = target
      if (reduce.matches) {
        window.scrollTo(0, target)
        heading = null
        return
      }
      controls = animate(window.scrollY, target, {
        duration: DURATION,
        ease: EASE,
        onUpdate: (value) => window.scrollTo(0, value),
        onComplete: () => {
          controls = null
          heading = null
        },
      })
    }

    const onWheel = (event: WheelEvent) => {
      if (!wide.matches || event.ctrlKey || Math.abs(event.deltaY) < Math.abs(event.deltaX)) return
      event.preventDefault()
      const now = performance.now()
      const delta = Math.abs(event.deltaY)
      // Trackpads keep sending smaller and smaller events after a swipe
      // (momentum). Those belong to the same gesture; a pause or a sudden
      // stronger push is a new one.
      const newGesture = now - lastWheel > GESTURE_GAP_MS || (delta > lastDelta * 2 && delta >= 40)
      lastWheel = now
      lastDelta = delta
      if (!newGesture || delta < 2) return
      go(event.deltaY > 0 ? 1 : -1)
    }

    const onKey = (event: KeyboardEvent) => {
      if (!wide.matches || event.altKey || event.ctrlKey || event.metaKey || isTyping(event.target)) return
      const down = event.key === 'ArrowDown' || event.key === 'PageDown' || (event.key === ' ' && !event.shiftKey)
      const up = event.key === 'ArrowUp' || event.key === 'PageUp' || (event.key === ' ' && event.shiftKey)
      if (!down && !up) return
      event.preventDefault()
      go(down ? 1 : -1)
    }

    window.addEventListener('wheel', onWheel, { passive: false })
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('wheel', onWheel)
      window.removeEventListener('keydown', onKey)
      controls?.stop()
    }
  }, [])
}
