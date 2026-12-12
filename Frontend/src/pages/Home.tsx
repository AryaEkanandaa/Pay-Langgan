import { MotionConfig } from 'motion/react'
import LandingNav from '../components/landing/LandingNav'
import Hero from '../components/landing/Hero'
import BusinessStrip from '../components/landing/BusinessStrip'
import DashboardTour from '../components/landing/DashboardTour'
import HowItWorks from '../components/landing/HowItWorks'
import Features from '../components/landing/Features'
import Pricing from '../components/landing/Pricing'
import CtaFooter from '../components/landing/CtaFooter'
import '../components/landing/landing.css'

export default function Home() {
  return (
    // reducedMotion="user": with the OS setting on, Motion skips transforms
    // and shows every section in its final state.
    <MotionConfig reducedMotion="user">
      <div className="lp">
        <LandingNav />
        <main>
          <Hero />
          <BusinessStrip />
          <DashboardTour />
          <HowItWorks />
          <Features />
          <Pricing />
        </main>
        <div className="lp-end">
          <CtaFooter />
        </div>
      </div>
    </MotionConfig>
  )
}
