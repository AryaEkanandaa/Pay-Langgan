import { MotionConfig } from 'motion/react'
import LandingNav from '../components/landing/LandingNav'
import Hero from '../components/landing/Hero'
import HowItWorks from '../components/landing/HowItWorks'
import Features from '../components/landing/Features'
import Security from '../components/landing/Security'
import Pricing from '../components/landing/Pricing'
import PaymentMarquee from '../components/landing/PaymentMarquee'
import { FinalCta, LandingFooter } from '../components/landing/FinalCta'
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
          <HowItWorks />
          <Features />
          <Security />
          <Pricing />
          <PaymentMarquee />
          <FinalCta />
        </main>
        <LandingFooter />
      </div>
    </MotionConfig>
  )
}
