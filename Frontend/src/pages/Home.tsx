import Navbar from '../components/layout/Navbar'
import Footer from '../components/layout/Footer'
import Hero from '../components/sections/Hero'
import HowItWorks from '../components/sections/HowItWorks'
import Features from '../components/sections/Features'
import Pricing from '../components/sections/Pricing'
import CTA from '../components/sections/CTA'
import { ReceiptTicker } from '../components/sections/PaperBits'
import '../components/sections/landing.css'

export default function Home() {
  return (
    <div className="lp">
      <Navbar />
      <main>
        <Hero />
        <section className="lp-statement lp-screen">
          <div className="lp-wrap">
            <p className="lp-statement-text">
              <span>Satu dashboard untuk bisnis yang menjual langganan.</span> Katalog,
              pelanggan, invoice, pembayaran, dan laporan pendapatan ada di satu
              tempat, untuk Anda dan tim.
            </p>
          </div>
          <ReceiptTicker />
        </section>
        <HowItWorks />
        <Features />
        <Pricing />
        <div className="lp-end">
          <CTA />
          <Footer />
        </div>
      </main>
    </div>
  )
}
