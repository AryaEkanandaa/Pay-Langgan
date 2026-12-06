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

/** The track is rendered twice so the loop is seamless at -100%. */
function Row({ items, reverse = false }: { items: BusinessExample[]; reverse?: boolean }) {
  return (
    <div className={`lp-marquee-row ${reverse ? 'is-reverse' : ''}`}>
      {[0, 1].map((copy) => (
        <div key={copy} className="lp-marquee-track">
          {items.map((item) => (
            <BusinessCard key={`${copy}-${item.kind}`} item={item} />
          ))}
        </div>
      ))}
    </div>
  )
}

/** Who PayLanggan fits: kinds of businesses with recurring billing. The cards
 *  are illustrations, not customers, so they name a kind of business only.
 *  Shown under the pricing card, in the same screen. */
export default function BusinessMarquee() {
  return (
    <div className="lp-fit">
      <p className="lp-fit-label">Cocok untuk berbagai usaha dengan pembayaran berulang</p>
      <div className="lp-marquee" aria-hidden="true">
        <Row items={businessRowA} />
        <Row items={businessRowB} reverse />
      </div>
    </div>
  )
}
