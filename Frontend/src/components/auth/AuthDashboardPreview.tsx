import { motion } from 'motion/react'
import { CheckCircle2, CreditCard, FileText, LayoutDashboard, Repeat, Users } from 'lucide-react'

/*
 * A small, static picture of the PayLanggan dashboard for the blue auth panel.
 * Colours are fixed hex values: the white card must stay white in dark mode,
 * where the global .text-ink / bg-white/* overrides would recolour it.
 */

const bars = [38, 52, 44, 63, 58, 76, 70, 92]

const invoices = [
  { customer: 'Toko Sinar Jaya', amount: 'Rp 349.000', paid: true },
  { customer: 'Klinik Sehat', amount: 'Rp 1.250.000', paid: false },
  { customer: 'Kopi Pagi', amount: 'Rp 199.000', paid: true },
]

const navIcons = [LayoutDashboard, Users, Repeat, FileText, CreditCard]

export default function AuthDashboardPreview() {
  return (
    <div aria-hidden="true" className="pointer-events-none relative mx-auto w-full max-w-[360px] select-none">
      <motion.div
        animate={{ y: [0, -6, 0] }}
        transition={{ duration: 6, repeat: Infinity, ease: 'easeInOut' }}
        className="flex overflow-hidden rounded-[12px] bg-[#ffffff] text-left shadow-[0_24px_48px_-20px_rgba(11,13,23,0.6)]"
      >
        <div className="flex w-10 shrink-0 flex-col items-center gap-2.5 border-r border-[#e6e8f0] bg-[#f6f7fb] py-3">
          <span className="mb-1 size-4 rounded-[5px] bg-[#2747c9]" />
          {navIcons.map((Icon, index) => (
            <span
              key={index}
              className={`flex size-6 items-center justify-center rounded-[6px] ${index === 0 ? 'bg-[#2747c9]/12 text-[#2747c9]' : 'text-[#9296a6]'}`}
            >
              <Icon size={12} strokeWidth={2.25} />
            </span>
          ))}
        </div>

        <div className="min-w-0 flex-1 p-3.5">
          <div className="flex items-end justify-between gap-2">
            <div>
              <p className="text-[10px] font-medium text-[#9296a6]">Pendapatan bulan ini</p>
              <p className="mt-0.5 text-[17px] font-bold tracking-tight text-[#1c2430]">Rp 12,4 jt</p>
            </div>
            <span className="rounded-[5px] bg-[#e7f5ee] px-1.5 py-0.5 text-[10px] font-semibold text-[#1f7a4d]">+18%</span>
          </div>

          <div className="mt-3 flex h-14 items-end gap-1.5">
            {bars.map((height, index) => (
              <motion.span
                key={index}
                initial={{ scaleY: 0.2 }}
                animate={{ scaleY: 1 }}
                transition={{ duration: 0.6, delay: 0.25 + index * 0.05, ease: [0.22, 1, 0.36, 1] }}
                style={{ height: `${height}%` }}
                className={`flex-1 origin-bottom rounded-t-[3px] ${index === bars.length - 1 ? 'bg-[#2747c9]' : 'bg-[#2747c9]/20'}`}
              />
            ))}
          </div>

          <ul className="mt-3 space-y-1.5">
            {invoices.map((invoice) => (
              <li key={invoice.customer} className="flex items-center gap-2 rounded-[6px] border border-[#e6e8f0] px-2 py-1.5">
                <span className="min-w-0 flex-1 truncate text-[10.5px] font-medium text-[#1c2430]">{invoice.customer}</span>
                <span className="text-[10.5px] tabular-nums text-[#5c5f6b]">{invoice.amount}</span>
                <span
                  className={`rounded-[4px] px-1.5 py-px text-[9px] font-semibold ${
                    invoice.paid ? 'bg-[#e7f5ee] text-[#1f7a4d]' : 'bg-[#fdf3dc] text-[#9a6700]'
                  }`}
                >
                  {invoice.paid ? 'Lunas' : 'Menunggu'}
                </span>
              </li>
            ))}
          </ul>
        </div>
      </motion.div>

      <motion.div
        animate={{ y: [0, 6, 0] }}
        transition={{ duration: 5, repeat: Infinity, ease: 'easeInOut', delay: 0.8 }}
        className="absolute -bottom-5 -right-6 flex items-center gap-2 rounded-[10px] bg-[#ffffff] px-3 py-2 text-left shadow-[0_16px_32px_-14px_rgba(11,13,23,0.65)]"
      >
        <CheckCircle2 size={18} className="shrink-0 text-[#1f7a4d]" />
        <span>
          <span className="block text-[10px] text-[#9296a6]">Pembayaran diterima</span>
          <span className="block text-[12px] font-bold text-[#1c2430]">+Rp 349.000</span>
        </span>
      </motion.div>
    </div>
  )
}
