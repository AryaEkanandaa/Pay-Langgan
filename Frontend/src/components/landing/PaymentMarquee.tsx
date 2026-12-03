import StatusStamp from '../ui/StatusStamp'
import { samplePayments, type SamplePayment } from './data'
import { Reveal } from './motion'

function PaymentCard({ item }: { item: SamplePayment }) {
  return (
    <div className="lp-pay">
      <span className="lp-avatar" style={{ background: item.color }}>
        {item.initials}
      </span>
      <div className="lp-pay-text">
        <p className="lp-pay-name">{item.name}</p>
        <p className="lp-muted lp-num">
          {item.plan}, {item.amount}
        </p>
      </div>
      <StatusStamp tone={item.tone}>{item.label}</StatusStamp>
    </div>
  )
}

/** The track is rendered twice so the loop is seamless at -100%. */
function Row({ items, reverse = false }: { items: SamplePayment[]; reverse?: boolean }) {
  return (
    <div className={`lp-marquee-row ${reverse ? 'is-reverse' : ''}`}>
      {[0, 1].map((copy) => (
        <div key={copy} className="lp-marquee-track">
          {items.map((item) => (
            <PaymentCard key={`${copy}-${item.name}`} item={item} />
          ))}
        </div>
      ))}
    </div>
  )
}

export default function PaymentMarquee() {
  const half = Math.ceil(samplePayments.length / 2)
  return (
    <section className="lp-flow" aria-label="Contoh aliran tagihan">
      <Reveal>
        <p className="lp-flow-label">Contoh tagihan yang berjalan setiap hari di berbagai jenis usaha langganan</p>
      </Reveal>
      <div className="lp-marquee" aria-hidden="true">
        <Row items={samplePayments.slice(0, half)} />
        <Row items={samplePayments.slice(half)} reverse />
      </div>
    </section>
  )
}
