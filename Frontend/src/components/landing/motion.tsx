import type { ReactNode } from 'react'
import { motion } from 'motion/react'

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
