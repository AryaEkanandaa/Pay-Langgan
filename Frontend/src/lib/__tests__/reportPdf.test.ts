import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { PDFDocument, PDFPage } from 'pdf-lib'
import type { DashboardSummary, DashboardTotalKey } from '../api'
import { exportBusinessReportPdf, exportPlatformReportPdf } from '../reportPdf'

let downloads: { name: string; blob: Blob }[]
let drawn: string[]

beforeEach(() => {
  downloads = []
  drawn = []
  let pending: Blob | undefined
  vi.stubGlobal('URL', { createObjectURL: (blob: Blob) => { pending = blob; return 'blob:test' }, revokeObjectURL: () => {} })
  vi.stubGlobal('window', { setTimeout: () => 0 })
  vi.stubGlobal('document', {
    body: { appendChild: () => {} },
    createElement: () => {
      const anchor = { href: '', download: '', click: () => { downloads.push({ name: anchor.download, blob: pending! }) }, remove: () => {} }
      return anchor
    },
  })
  const drawText = PDFPage.prototype.drawText
  vi.spyOn(PDFPage.prototype, 'drawText').mockImplementation(function (this: PDFPage, text, options) {
    drawn.push(text)
    return drawText.call(this, text, options)
  })
})
afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const summary: DashboardSummary = {
  active_customers: 2, active_subscriptions: 2, new_subscriptions: 1, cancelled_subscriptions: 0,
  revenue_this_month: 100000, mrr: 7654321, outstanding_amount: 200000, overdue_amount: 100000, due_invoices: 1,
  payments_succeeded: 1, payments_failed: 0, autopay_succeeded: 0, autopay_failed: 0,
  monthly_performance: Array.from({ length: 7 }, (_, i) => ({ month: `Bulan ${i}`, value: i * 10000 })),
  yearly_breakdown: Array.from({ length: 5 }, (_, i) => ({ year: String(2022 + i), income: i * 100000 })),
  revenue_by_plan: [{ plan_id: 'p1', name: 'Paket Élite 🛒', amount: 100000 }],
}

async function onlyPdf() {
  expect(downloads).toHaveLength(1)
  const bytes = new Uint8Array(await downloads[0].blob.arrayBuffer())
  expect(new TextDecoder().decode(bytes.subarray(0, 5))).toBe('%PDF-')
  return PDFDocument.load(bytes)
}
const text = () => drawn.join('\n')

describe('report PDFs', () => {
  it('writes the monthly business report with money for admins', async () => {
    await exportBusinessReportPdf(summary, 'biz-demo', false)
    const pdf = await onlyPdf()
    expect(pdf.getPageCount()).toBeGreaterThanOrEqual(1)
    expect(downloads[0].name).toMatch(/^paylanggan-laporan-bisnis-\d{4}-\d{2}-\d{2}\.pdf$/)
    expect(text()).toContain('MRR dari langganan aktif')
    expect(text()).toMatch(/7\.654\.321/)
    // Standard fonts cannot draw accents or emoji; they are replaced, not dropped.
    expect(text()).toContain('Paket Elite ?')
  })

  it('leaves money out for sales', async () => {
    await exportBusinessReportPdf(summary, 'biz-demo', true)
    await onlyPdf()
    expect(text()).toContain('Pelanggan aktif')
    expect(text()).not.toMatch(/MRR|Pendapatan|Rp/)
  })

  it('writes a period report in the business time zone with comparisons', async () => {
    const zero = { revenue: 0, new_subscriptions: 0, cancelled_subscriptions: 0, payments_succeeded: 0, payments_failed: 0, autopay_succeeded: 0, autopay_failed: 0, plan_revenue: 0 }
    const change = Object.fromEntries(Object.keys(zero).map((key) => [key, null])) as Record<DashboardTotalKey, number | null>
    change.new_subscriptions = -12.5
    await exportBusinessReportPdf({
      ...summary,
      range_stats: {
        from: '2026-11-09', to: '2026-12-08', timezone: 'Asia/Jakarta', granularity: 'day', revenue_by_plan: [],
        series: [{ date: '2026-12-01', revenue: 50000, new_subscriptions: 3, cancelled_subscriptions: 1, payments_succeeded: 2, payments_failed: 0, autopay_succeeded: 0, autopay_failed: 0 }],
        comparison: { previous_from: '2026-10-10', previous_to: '2026-11-08', current: zero, previous: zero, change, previous_series: [] },
      },
    }, 'biz-demo', false, { from: '2026-11-09', to: '2026-12-08', timezone: 'Asia/Jakarta' })
    await onlyPdf()
    expect(downloads[0].name).toBe('ringkasan-paylanggan_2026-11-09_2026-12-08.pdf')
    expect(text()).toContain('Zona waktu: Asia/Jakarta (WIB)')
    expect(text()).toMatch(/Dibuat: .* WIB/)
    expect(text()).toContain('9 Nov 2026 - 8 Des 2026')
    // The PDF font has no minus sign, so a decrease uses a hyphen.
    expect(text()).toMatch(/Langganan baru[\s\S]*3 \(-12,5%/)
    expect(text()).toContain('Belum ada data pada rentang ini.')
  })

  it('refuses a period report without range statistics', async () => {
    await expect(exportBusinessReportPdf(summary, 'biz-demo', false, { from: '2026-11-09', to: '2026-12-08', timezone: 'Asia/Jakarta' })).rejects.toThrow('Statistik rentang belum tersedia.')
    expect(downloads).toHaveLength(0)
  })

  it('writes the platform report in WITA', async () => {
    await exportPlatformReportPdf({ active_businesses: 1, past_due_businesses: 1, revenue_this_month: 300000, outstanding_amount: 300000, failed_autopay_this_month: 1 })
    await onlyPdf()
    expect(downloads[0].name).toMatch(/^paylanggan-laporan-platform-\d{4}-\d{2}-\d{2}\.pdf$/)
    expect(text()).toMatch(/Dibuat: .* WITA/)
    expect(text()).toContain('Bisnis menunggak')
  })
})
