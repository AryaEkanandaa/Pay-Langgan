import StatusStamp from '../ui/StatusStamp'
import { businessRowA, businessRowB, type BusinessExample } from './data'

function BusinessCard({ item }: { item: BusinessExample }) {
  return (
    <div className="lp-pay">
      <div className="lp-pay-text">
        <p className="lp-pay-name">{item.kind}</p>
        <p className="lp-muted lp-num">
          {item.plan}, {item.amount}
        </p>
      </div>
      <StatusStamp tone={item.tone}>{item.label}</StatusStamp>
    </div>
  )
}

const items = [...businessRowA, ...businessRowB]

/** Who PayLanggan fits, in the strip under the hero. The cards are
 *  illustrations, not customers, so they name a kind of business only.
 *  The track is rendered twice so the loop is seamless at -100%. */
export default function BusinessStrip() {
  return (
    <section className="lp-strip" aria-label="Jenis usaha yang cocok">
      <div className="lp-wrap lp-strip-inner">
        <p className="lp-strip-label">Cocok untuk berbagai usaha dengan pembayaran berulang.</p>
        <div className="lp-marquee" aria-hidden="true">
          {[0, 1].map((copy) => (
            <div key={copy} className="lp-marquee-track">
              {items.map((item) => (
                <BusinessCard key={`${copy}-${item.kind}`} item={item} />
              ))}
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}
