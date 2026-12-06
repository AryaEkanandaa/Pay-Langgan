/**
 * Section-by-section scrolling for the landing page.
 *
 * The page is a list of stops: each section (and each how-it-works step) has
 * a top and a bottom in page coordinates. One scroll gesture moves to the next
 * or previous stop. A stop taller than the screen is first scrolled through
 * in screen-sized pieces, so its bottom is never skipped.
 */

export interface SnapStop {
  top: number
  bottom: number
}

/** How far a step inside a tall section moves, as a share of the screen. */
const INNER_STEP = 0.85
/** Positions this close count as the same place (sub-pixel rounding). */
const EPSILON = 4

/**
 * Where to scroll for one gesture, or null to leave the page where it is
 * (already at the first or last stop, or no stops at all).
 */
export function snapTarget(stops: SnapStop[], y: number, direction: 1 | -1, viewport: number): number | null {
  if (stops.length === 0) return null
  const sorted = [...stops].sort((a, b) => a.top - b.top)

  // The stop the screen's top edge is in (or the last one above it).
  let index = -1
  for (let i = 0; i < sorted.length; i++) {
    if (sorted[i].top <= y + EPSILON) index = i
  }

  if (direction > 0) {
    if (index >= 0) {
      const current = sorted[index]
      const lastStart = current.bottom - viewport
      if (lastStart - y > EPSILON) return Math.min(y + viewport * INNER_STEP, lastStart)
    }
    const next = sorted[index + 1]
    return next ? next.top : null
  }

  if (index < 0) return null
  const current = sorted[index]
  if (y - current.top > EPSILON) return Math.max(current.top, y - viewport * INNER_STEP)
  const previous = sorted[index - 1]
  if (!previous) return null
  // Land on the last screen of a tall previous section, not its top.
  return Math.max(previous.top, previous.bottom - viewport)
}
