import { useRef, useState, type KeyboardEvent } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import DashboardWindow, { dashboardViews, type DashboardView } from './DashboardWindow'
import { ease, Reveal } from './motion'

/**
 * A look inside the dashboard. The visitor picks a page with the tabs; nothing
 * changes on its own, so what they are reading never moves away. Tabs follow
 * the ARIA tabs pattern: arrow keys, Home and End move between them.
 */
export default function DashboardTour() {
  const [view, setView] = useState<DashboardView>('ringkasan')
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([])

  function onKey(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    const last = dashboardViews.length - 1
    const next =
      event.key === 'ArrowRight' ? (index === last ? 0 : index + 1)
      : event.key === 'ArrowLeft' ? (index === 0 ? last : index - 1)
      : event.key === 'Home' ? 0
      : event.key === 'End' ? last
      : null
    if (next === null) return
    event.preventDefault()
    setView(dashboardViews[next].id)
    tabRefs.current[next]?.focus()
  }

  return (
    <section id="dashboard" className="lp-section">
      <div className="lp-wrap">
        <Reveal className="lp-section-head">
          <h2 className="lp-h2">
            Lihat dashboard-nya.{' '}
            <span className="lp-tone">Semua yang terjadi pada langganan Anda tercatat di satu tempat.</span>
          </h2>
        </Reveal>

        <div className="lp-tour-tabs" role="tablist" aria-label="Halaman dashboard">
          {dashboardViews.map((item, index) => {
            const selected = item.id === view
            return (
              <button
                key={item.id}
                ref={(element) => {
                  tabRefs.current[index] = element
                }}
                type="button"
                role="tab"
                id={`lp-tour-tab-${item.id}`}
                aria-selected={selected}
                aria-controls="lp-tour-panel"
                tabIndex={selected ? 0 : -1}
                className={`lp-tour-tab ${selected ? 'is-active' : ''}`}
                onClick={() => setView(item.id)}
                onKeyDown={(event) => onKey(event, index)}
              >
                <strong>{item.label}</strong>
                <span>{item.caption}</span>
              </button>
            )
          })}
        </div>

        <Reveal delay={0.1}>
          <div
            id="lp-tour-panel"
            role="tabpanel"
            aria-labelledby={`lp-tour-tab-${view}`}
            className="lp-tour-stage"
          >
            <AnimatePresence mode="wait" initial={false}>
              <motion.div
                key={view}
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.2, ease }}
              >
                <DashboardWindow view={view} />
              </motion.div>
            </AnimatePresence>
          </div>
        </Reveal>
      </div>
    </section>
  )
}
