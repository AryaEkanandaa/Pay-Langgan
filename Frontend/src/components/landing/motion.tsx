import { useEffect, useState, type ReactNode } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'

/** One easing for every entrance on the landing page: fast start, soft landing. */
export const ease = [0.22, 1, 0.36, 1] as const

/** Fades and lifts its children once, when they scroll into view. */
export function Reveal({
  children,
  delay = 0,
  y = 28,
  className,
}: {
  children: ReactNode
  delay?: number
  y?: number
  className?: string
}) {
  return (
    <motion.div
      className={className}
      initial={{ opacity: 0, y }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, margin: '-60px' }}
      transition={{ duration: 0.8, ease, delay }}
    >
      {children}
    </motion.div>
  )
}

/** Cycles through words in place. All words are laid in one grid cell so the
 *  line keeps the width of the longest one and nothing around it jumps. */
export function RotatingWord({ words, interval = 2600 }: { words: string[]; interval?: number }) {
  const [index, setIndex] = useState(0)
  const reduce = useReducedMotion()

  useEffect(() => {
    if (reduce) return
    const timer = window.setInterval(() => setIndex((value) => (value + 1) % words.length), interval)
    return () => window.clearInterval(timer)
  }, [interval, reduce, words.length])

  return (
    <span className="lp-rotate">
      {words.map((word) => (
        <span key={word} className="lp-rotate-ghost" aria-hidden="true">
          {word}
        </span>
      ))}
      <AnimatePresence mode="popLayout" initial={false}>
        <motion.span
          key={words[index]}
          className="lp-rotate-word"
          initial={{ y: '50%', opacity: 0 }}
          animate={{ y: '0%', opacity: 1 }}
          exit={{ y: '-50%', opacity: 0 }}
          transition={{ duration: 0.45, ease }}
        >
          {words[index]}
        </motion.span>
      </AnimatePresence>
    </span>
  )
}
