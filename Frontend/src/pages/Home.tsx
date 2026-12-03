import { MotionConfig } from 'motion/react'
import LandingNav from '../components/landing/LandingNav'
import Hero from '../components/landing/Hero'
import HowItWorks from '../components/landing/HowItWorks'
import Features from '../components/landing/Features'
import Pricing from '../components/landing/Pricing'
import { FinalCta, LandingFooter } from '../components/landing/FinalCta'
import useSectionSnap from '../components/landing/useSectionSnap'
import '../components/landing/landing.css'

export default function Home() {
  useSectionSnap()

  return (
    // reducedMotion="user": with the OS setting on, Motion skips transforms
    // and shows every section in its final state.
    <MotionConfig reducedMotion="user">
      <div className="lp">
        <LandingNav />
        <main>
          <Hero />
          <HowItWorks />
          <Features />
          <Pricing />
          <div className="lp-end lp-snap">
            <FinalCta />
            <LandingFooter />
          </div>
        </main>
      </div>
    </MotionConfig>
  )
}
