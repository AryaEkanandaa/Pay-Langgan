import type { HTMLAttributes, ReactNode } from 'react'

interface GlassPanelProps extends HTMLAttributes<HTMLDivElement> {
  children: ReactNode
}

export default function GlassPanel({ children, className = '', ...props }: GlassPanelProps) {
  return (
    <div
      className={`glass rounded-2xl p-6 text-ink ${className}`}
      {...props}
    >
      {children}
    </div>
  )
}
