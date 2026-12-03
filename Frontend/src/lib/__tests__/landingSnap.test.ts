import { describe, expect, it } from 'vitest'
import { snapTarget, type SnapStop } from '../landingSnap'

const vh = 800
// hero (one screen), five step screens, a tall features section, the end.
const stops: SnapStop[] = [
  { top: 0, bottom: 800 },
  { top: 800, bottom: 1600 },
  { top: 1600, bottom: 2400 },
  { top: 2400, bottom: 3200 },
  { top: 3200, bottom: 4000 },
  { top: 4000, bottom: 4800 },
  { top: 4800, bottom: 6000 },
  { top: 6000, bottom: 6800 },
]

describe('snapTarget', () => {
  it('moves one stop down per gesture', () => {
    expect(snapTarget(stops, 0, 1, vh)).toBe(800)
    expect(snapTarget(stops, 800, 1, vh)).toBe(1600)
  })

  it('moves one stop up per gesture', () => {
    expect(snapTarget(stops, 1600, -1, vh)).toBe(800)
    expect(snapTarget(stops, 800, -1, vh)).toBe(0)
  })

  it('treats a position a few pixels off as the stop itself', () => {
    expect(snapTarget(stops, 798, 1, vh)).toBe(1600)
    expect(snapTarget(stops, 802, -1, vh)).toBe(0)
  })

  it('scrolls through a section taller than the screen before leaving it', () => {
    expect(snapTarget(stops, 4800, 1, vh)).toBe(5200)
    expect(snapTarget(stops, 5200, 1, vh)).toBe(6000)
  })

  it('lands on the last screen of a tall section when going back up', () => {
    expect(snapTarget(stops, 6000, -1, vh)).toBe(5200)
    expect(snapTarget(stops, 5200, -1, vh)).toBe(4800)
  })

  it('returns to the top of the current stop when stopped mid-way', () => {
    expect(snapTarget(stops, 1000, -1, vh)).toBe(800)
    expect(snapTarget(stops, 1000, 1, vh)).toBe(1600)
  })

  it('does nothing past the first or last stop', () => {
    expect(snapTarget(stops, 0, -1, vh)).toBeNull()
    expect(snapTarget(stops, 6000, 1, vh)).toBeNull()
    expect(snapTarget([], 0, 1, vh)).toBeNull()
  })
})
