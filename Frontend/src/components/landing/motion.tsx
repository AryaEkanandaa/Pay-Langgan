import { useEffect, useRef, useState, type CSSProperties, type MouseEvent, type ReactNode } from 'react'
import {
  animate,
  AnimatePresence,
  motion,
  useInView,
  useMotionValue,
  useReducedMotion,
  useSpring,
  useTransform,
} from 'motion/react'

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

/**
 * A heading whose words rise out of a mask one after another. Screen readers
 * get the full sentence from aria-label; the animated word spans are hidden.
 */
export function WordsReveal({
  text,
  as: Tag = 'h2',
  className,
  delay = 0,
  immediate = false,
}: {
  text: string
  as?: 'h1' | 'h2' | 'p'
  className?: string
  delay?: number
  /** Play on mount instead of on scroll (used above the fold). */
  immediate?: boolean
}) {
  const words = text.split(' ')
  const trigger = immediate
    ? { animate: 'shown' as const }
    : { whileInView: 'shown' as const, viewport: { once: true, margin: '-60px' } }

  return (
    <Tag className={className} aria-label={text}>
      <motion.span
        aria-hidden="true"
        initial="hidden"
        {...trigger}
        transition={{ staggerChildren: 0.055, delayChildren: delay }}
        className="lp-words"
      >
        {words.map((word, index) => (
          <span key={`${word}-${index}`} className="lp-word-mask">
            <motion.span
              className="lp-word"
              variants={{
                hidden: { y: '110%', opacity: 0 },
                shown: { y: '0%', opacity: 1, transition: { duration: 0.75, ease } },
              }}
            >
              {word}
            </motion.span>
          </span>
        ))}
      </motion.span>
    </Tag>
  )
}

/** Cycles through words in place. All words are laid in one grid cell so the
 *  line keeps the width of the longest one and nothing around it jumps. */
export function RotatingWord({ words, interval = 2200 }: { words: string[]; interval?: number }) {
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
          initial={{ y: '60%', opacity: 0, filter: 'blur(8px)' }}
          animate={{ y: '0%', opacity: 1, filter: 'blur(0px)' }}
          exit={{ y: '-60%', opacity: 0, filter: 'blur(8px)' }}
          transition={{ duration: 0.55, ease }}
        >
          {words[index]}
        </motion.span>
      </AnimatePresence>
    </span>
  )
}

const rupiah = new Intl.NumberFormat('id-ID')

/** Counts from zero to `to` the first time it is seen. */
export function CountUp({
  to,
  prefix = '',
  suffix = '',
  duration = 1.6,
  className,
}: {
  to: number
  prefix?: string
  suffix?: string
  duration?: number
  className?: string
}) {
  const ref = useRef<HTMLSpanElement>(null)
  const inView = useInView(ref, { once: true, margin: '-40px' })
  const reduce = useReducedMotion()
  const [value, setValue] = useState(reduce ? to : 0)

  useEffect(() => {
    if (!inView || reduce) return
    const controls = animate(0, to, {
      duration,
      ease: [0.16, 1, 0.3, 1],
      onUpdate: (latest) => setValue(Math.round(latest)),
    })
    return () => controls.stop()
  }, [duration, inView, reduce, to])

  return (
    <span ref={ref} className={className}>
      {prefix}
      {rupiah.format(value)}
      {suffix}
    </span>
  )
}

/** Pulls its child a little toward the pointer, then springs back. */
export function Magnetic({ children, strength = 0.28 }: { children: ReactNode; strength?: number }) {
  const x = useMotionValue(0)
  const y = useMotionValue(0)
  const springX = useSpring(x, { stiffness: 220, damping: 18, mass: 0.4 })
  const springY = useSpring(y, { stiffness: 220, damping: 18, mass: 0.4 })

  const onMove = (event: MouseEvent<HTMLSpanElement>) => {
    const rect = event.currentTarget.getBoundingClientRect()
    x.set((event.clientX - rect.left - rect.width / 2) * strength)
    y.set((event.clientY - rect.top - rect.height / 2) * strength)
  }
  const onLeave = () => {
    x.set(0)
    y.set(0)
  }

  return (
    <motion.span className="lp-magnetic" style={{ x: springX, y: springY }} onMouseMove={onMove} onMouseLeave={onLeave}>
      {children}
    </motion.span>
  )
}

/** Tilts its children in 3D toward the pointer. */
export function Tilt({ children, className, max = 10 }: { children: ReactNode; className?: string; max?: number }) {
  const px = useMotionValue(0.5)
  const py = useMotionValue(0.5)
  const rotateY = useSpring(useTransform(px, [0, 1], [-max, max]), { stiffness: 120, damping: 16 })
  const rotateX = useSpring(useTransform(py, [0, 1], [max, -max]), { stiffness: 120, damping: 16 })

  const onMove = (event: MouseEvent<HTMLDivElement>) => {
    const rect = event.currentTarget.getBoundingClientRect()
    px.set((event.clientX - rect.left) / rect.width)
    py.set((event.clientY - rect.top) / rect.height)
  }
  const onLeave = () => {
    px.set(0.5)
    py.set(0.5)
  }

  return (
    <div className={`lp-tilt ${className ?? ''}`} onMouseMove={onMove} onMouseLeave={onLeave}>
      <motion.div className="lp-tilt-inner" style={{ rotateX, rotateY }}>
        {children}
      </motion.div>
    </div>
  )
}

/** A card with a soft light that follows the pointer (CSS reads --mx/--my). */
export function SpotlightCard({
  children,
  className = '',
  style,
}: {
  children: ReactNode
  className?: string
  style?: CSSProperties
}) {
  const onMove = (event: MouseEvent<HTMLDivElement>) => {
    const rect = event.currentTarget.getBoundingClientRect()
    event.currentTarget.style.setProperty('--mx', `${event.clientX - rect.left}px`)
    event.currentTarget.style.setProperty('--my', `${event.clientY - rect.top}px`)
  }
  return (
    <div className={`lp-spot ${className}`} style={style} onMouseMove={onMove}>
      {children}
    </div>
  )
}
