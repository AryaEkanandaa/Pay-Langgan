import { useCallback, useEffect, useRef, useState } from 'react'
import ConfirmDialog from '../../components/ui/ConfirmDialog'
import CopyButton from '../../components/ui/CopyButton'
import { useConfirmAction } from '../../hooks/useConfirmAction'
import { Eye, FileText, Link2, Printer } from 'lucide-react'
import DashboardPageHeader from '../../components/dashboard/DashboardPageHeader'
import Modal from '../../components/ui/Modal'
import SendEmailButton from '../../components/billing/SendEmailButton'
import Select from '../../components/ui/Select'
import DataTable, { tableCell, tableRow } from '../../components/ui/DataTable'
import EmptyState from '../../components/ui/EmptyState'
import ErrorMessage from '../../components/ui/ErrorMessage'
import Pagination from '../../components/ui/Pagination'
import SearchInput from '../../components/ui/SearchInput'
import StatusStamp from '../../components/ui/StatusStamp'
import SubmitButton from '../../components/ui/SubmitButton'
import TextButton from '../../components/ui/TextButton'
import { useAuth } from '../../context/AuthContext'
import {
  ApiError,
  getInvoiceEmail,
  previewInvoiceEmail,
  type InvoiceEmailState,
  createCheckoutLink,
  getInvoice,
  getMyBusiness,
  listInvoices,
  markInvoicePaid,
  type Invoice,
  type InvoiceDetail,
  type InvoiceStatus,
  type CheckoutLink,
} from '../../lib/api'
import { formatCurrency, formatDate as formatDateText } from '../../lib/format'
import { printInvoiceDocument } from '../../lib/printInvoice'
import { invoiceStamp } from '../../lib/statusStamps'
import { deliveryStatusText } from '../../lib/emailDelivery'

const PAGE_SIZE = 10


function formatDate(value: string | null) {
  return formatDateText(value)
}

export default function InvoicePage() {
  const { auth } = useAuth()
  const token = auth?.token
  const [invoices, setInvoices] = useState<Invoice[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState<InvoiceStatus | undefined>()
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [selectedInvoice, setSelectedInvoice] = useState<InvoiceDetail | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [actionID, setActionID] = useState<string | null>(null)
  const [checkoutLink, setCheckoutLink] = useState<CheckoutLink | null>(null)
  const [emailState, setEmailState] = useState<InvoiceEmailState | null>(null)
  const [emailPreview, setEmailPreview] = useState<{subject: string; html: string; logo_warning?: string} | null>(null)
  const [emailError, setEmailError] = useState<string | null>(null)
  const [emailBusy, setEmailBusy] = useState(false)
  const [isPrinting, setIsPrinting] = useState(false)
  const [printError, setPrintError] = useState<string | null>(null)
  const detailRequest = useRef<AbortController | null>(null)
  useEffect(() => () => detailRequest.current?.abort(), [])

  function closeDetail() {
    detailRequest.current?.abort()
    setSelectedInvoice(null)
    setDetailLoading(false)
  }

  const loadInvoices = useCallback(async () => {
    if (!token) return
    setIsLoading(true)
    setError(null)
    try {
      const result = await listInvoices(token, {
        page,
        limit: PAGE_SIZE,
        search: search || undefined,
        status,
      })
      setInvoices(result.items)
      setTotal(result.total)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal memuat data invoice.')
    } finally {
      setIsLoading(false)
    }
  }, [token, page, search, status])

  useEffect(() => {
    loadInvoices()
  }, [loadInvoices])

  async function openDetail(invoice: Invoice) {
    if (!token) return
    detailRequest.current?.abort()
    const controller = new AbortController()
    detailRequest.current = controller
    setEmailState(null)
    setEmailError(null)
    setEmailPreview(null)
    setPrintError(null)
    setSelectedInvoice(null)
    setCheckoutLink(null)
    setDetailLoading(true)
    try {
      const detail = await getInvoice(token, invoice.id, controller.signal)
      if (controller.signal.aborted) return
      setSelectedInvoice(detail)
      const email = await getInvoiceEmail(token, invoice.id, controller.signal)
      if (!controller.signal.aborted) setEmailState(email)
    } catch (err) {
      if (controller.signal.aborted) return
      setError(err instanceof ApiError ? err.message : 'Gagal memuat detail invoice.')
    } finally {
      if (!controller.signal.aborted) setDetailLoading(false)
    }
  }

  async function handleEmailPreview() {
    if (!token || !selectedInvoice) return
    setEmailBusy(true)
    setEmailError(null)
    try { setEmailPreview(await previewInvoiceEmail(token, selectedInvoice.id)) }
    catch (err) { setEmailError(err instanceof ApiError ? err.message : 'Gagal memproses email invoice.') }
    finally { setEmailBusy(false) }
  }

  async function handlePrint() {
    if (!token || !selectedInvoice || isPrinting) return
    setIsPrinting(true)
    setPrintError(null)
    try {
      const business = await getMyBusiness(token)
      await printInvoiceDocument(selectedInvoice, business)
    } catch (err) {
      setPrintError(err instanceof Error ? err.message : 'Gagal menyiapkan cetak invoice.')
    } finally { setIsPrinting(false) }
  }

  async function handleCreateCheckout(invoice: InvoiceDetail) {
    if (!token) return
    setActionID(invoice.id)
    setError(null)
    try {
      setCheckoutLink(await createCheckoutLink(token, invoice.id))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal membuat link pembayaran.')
    } finally {
      setActionID(null)
    }
  }

  const markPaidConfirm = useConfirmAction<Invoice>()

  function handleMarkPaid(invoice: Invoice) {
    markPaidConfirm.ask(invoice)
  }

  async function confirmMarkPaid() {
    await markPaidConfirm.run(async (invoice) => {
      if (!token) return
      setActionID(invoice.id)
      try {
        const updated = await markInvoicePaid(token, invoice.id)
        setSelectedInvoice(updated)
        await loadInvoices()
      } finally {
        setActionID(null)
      }
    }, 'Gagal memperbarui pembayaran invoice.')
  }

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const canMarkPaid = auth?.user.role === 'admin' || auth?.user.role === 'finance'

  if (!auth) return null

  return (
    <div>
      <DashboardPageHeader
        title="Invoice"
        description="Pantau tagihan, jatuh tempo, dan status pembayaran pelanggan."
      />

      <div className="mb-4 flex flex-wrap items-center gap-3">
        <SearchInput
          label="Cari nomor invoice atau pelanggan"
          placeholder="Cari nomor invoice atau pelanggan..."
          value={search}
          onChange={(event) => {
            setPage(1)
            setSearch(event.target.value)
          }}
          className="w-full max-w-sm"
        />
        <div className="w-full sm:w-[240px]">
          <Select
            label="Filter status invoice"
            hideLabel
            value={status ?? ''}
            onChange={(event) => {
              setPage(1)
              setStatus((event.target.value || undefined) as InvoiceStatus | undefined)
            }}
          >
            <option value="">Semua status</option>
            <option value="pending">Menunggu pembayaran</option>
            <option value="paid">Lunas</option>
            <option value="failed">Gagal</option>
            <option value="cancelled">Dibatalkan</option>
          </Select>
        </div>
      </div>

      <ErrorMessage message={error} className="mb-4" />

      {/* Phones get one card per invoice; the table needs 980px. Loading and
          empty states still come from the table, which then shows at every width. */}
      {invoices.length > 0 && (
        <ul className="space-y-3 md:hidden" aria-busy={isLoading} aria-label="Daftar invoice">
          {invoices.map((invoice) => {
            const stamp = invoiceStamp[invoice.status]
            return (
              <li key={invoice.id} className="glass rounded-[12px] p-4">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <p className="break-all text-[13px] font-semibold text-ink">{invoice.invoice_number}</p>
                    <p className="mt-1 truncate text-[13px] text-body">{invoice.customer_name} · {invoice.plan_name}</p>
                  </div>
                  <StatusStamp tone={stamp.tone}>{stamp.label}</StatusStamp>
                </div>
                <div className="mt-3 flex items-end justify-between gap-3">
                  <div>
                    <p className="tabular text-[15px] font-semibold text-ink">{formatCurrency(invoice.amount)}</p>
                    <p className="mt-1 text-[12px] text-muted">Jatuh tempo {formatDate(invoice.due_date)}</p>
                    {invoice.status === 'pending' && invoice.checkout_status === 'expired' && <p className="mt-1 text-xs font-medium text-body">Checkout kedaluwarsa</p>}
                  </div>
                  <TextButton onClick={() => openDetail(invoice)} className="inline-flex min-h-10 items-center gap-1.5" aria-label={`Detail invoice ${invoice.invoice_number}`}>
                    <Eye size={15} aria-hidden="true" /> Detail
                  </TextButton>
                </div>
              </li>
            )
          })}
        </ul>
      )}

      <div className={invoices.length > 0 ? 'hidden md:block' : undefined}>
      <DataTable
        loading={isLoading}
        rowCount={invoices.length}
        minWidth={980}
        columns={[{ label: 'Invoice' }, { label: 'Pelanggan' }, { label: 'Plan' }, { label: 'Jatuh tempo' }, { label: 'Total', align: 'right' }, { label: 'Status' }, { label: 'Aksi', hidden: true }]}
        empty={search || status
          ? <EmptyState title="Tidak ada invoice yang cocok" description="Ubah kata kunci pencarian atau filter status." />
          : <EmptyState icon={FileText} title="Belum ada invoice" description="Invoice terbit otomatis saat langganan dibuat atau diperpanjang." />}
      >
        {invoices.map((invoice) => {
          const stamp = invoiceStamp[invoice.status]
          return (
            <tr key={invoice.id} className={tableRow}>
              <td className={`${tableCell} font-semibold tracking-wide text-ink`}>{invoice.invoice_number}</td>
              <td className={tableCell}>
                <p className="font-medium text-ink">{invoice.customer_name}</p>
                <p className="mt-1 text-[12px] text-muted">{invoice.customer_email || '—'}</p>
              </td>
              <td className={`${tableCell} text-body`}>{invoice.plan_name}</td>
              <td className={`${tableCell} text-body`}>{formatDate(invoice.due_date)}</td>
              <td className={`${tableCell} tabular text-right font-semibold text-ink`}>{formatCurrency(invoice.amount)}</td>
              <td className={tableCell}>
                <StatusStamp tone={stamp.tone}>{stamp.label}</StatusStamp>
                {invoice.status === 'pending' && invoice.checkout_status === 'expired' && <p className="mt-2 text-xs font-medium text-body">Checkout kedaluwarsa</p>}
              </td>
              <td className={`${tableCell} text-right`}>
                <TextButton onClick={() => openDetail(invoice)} className="inline-flex items-center gap-1.5" aria-label={`Detail invoice ${invoice.invoice_number}`}>
                  <Eye size={15} aria-hidden="true" /> Detail
                </TextButton>
              </td>
            </tr>
          )
        })}
      </DataTable>
      </div>

      <Pagination page={page} totalPages={totalPages} total={total} noun="invoice" onPage={setPage} />

      <Modal
        open={detailLoading || selectedInvoice !== null}
        onClose={closeDetail}
        title={selectedInvoice?.invoice_number ?? 'Detail Invoice'}
      >
        {detailLoading ? (
          <p className="text-[13px] text-body">Memuat detail invoice...</p>
        ) : selectedInvoice ? (
          <div className="space-y-5">
            {selectedInvoice.status === 'pending' && selectedInvoice.checkout_status === 'expired' && <p className="rounded-xl bg-amber-50 p-3 text-sm text-amber-900 dark:bg-amber-950 dark:text-amber-200">Checkout sebelumnya sudah kedaluwarsa. Invoice belum lunas; pelanggan dapat melanjutkan pembayaran melalui portal atau tautan pembayaran baru.</p>}
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <p className="text-[13px] text-body">Ditagihkan kepada</p>
                <p className="mt-1 font-semibold text-ink">{selectedInvoice.customer_name}</p>
                <p className="text-[13px] text-muted">{selectedInvoice.customer_email || '—'}</p>
              </div>
              <StatusStamp tone={invoiceStamp[selectedInvoice.status].tone}>{invoiceStamp[selectedInvoice.status].label}</StatusStamp>
            </div>

            <div className="rounded-xl bg-paper p-4">
              <div className="flex items-center justify-between text-[13px]">
                <span className="text-body">{selectedInvoice.plan_name}</span>
                <span className="font-semibold text-ink">{formatCurrency(selectedInvoice.amount)}</span>
              </div>
              {selectedInvoice.items.length > 0 && (
                <div className="mt-3 space-y-2 border-t border-white/40 pt-3">
                  {selectedInvoice.items.map((item) => (
                    <div key={item.id} className="flex items-center justify-between text-[12px]">
                      <span className="text-body">{item.description} × {item.quantity}</span>
                      <span className="text-ink">{formatCurrency(item.subtotal)}</span>
                    </div>
                  ))}
                </div>
              )}
            </div>

            <div className="grid grid-cols-2 gap-3 text-[12px]">
              <div><p className="text-muted">Tanggal terbit</p><p className="mt-1 font-medium text-ink">{formatDate(selectedInvoice.created_at)}</p></div>
              <div><p className="text-muted">Jatuh tempo</p><p className="mt-1 font-medium text-ink">{formatDate(selectedInvoice.due_date)}</p></div>
              <div><p className="text-muted">Dibayar pada</p><p className="mt-1 font-medium text-ink">{formatDate(selectedInvoice.paid_at)}</p></div>
              <div><p className="text-muted">Metode pembayaran</p><p className="mt-1 font-medium capitalize text-ink">{selectedInvoice.payment?.provider || '—'}</p></div>
            </div>

            <section className="rounded-xl border border-border bg-paper p-4">
              <h3 className="text-[14px] font-semibold text-ink">Email invoice</h3>
              <p className="mt-1 text-[12px] text-muted">{emailState?.mode === 'smtp' ? 'Email dikirim oleh PayLanggan ke alamat pelanggan.' : emailState?.mode === 'preview' ? 'Mode preview: belum ada email yang dikirim ke pelanggan.' : 'Pengiriman email belum diaktifkan.'}</p>
              {emailState?.delivery && <p role="status" aria-live="polite" aria-atomic="true" className="mt-2 break-words text-[13px] text-body">{deliveryStatusText(emailState.delivery)} - {emailState.delivery.recipient}</p>}
              <ErrorMessage message={emailError} className="mt-2" />
              {selectedInvoice.status === 'pending' ? (
                <div className="mt-3 flex flex-wrap gap-2">
                  <SubmitButton type="button" variant="secondary" disabled={emailBusy} onClick={() => void handleEmailPreview()}>Preview email</SubmitButton>
                  {canMarkPaid && token && <SendEmailButton key={selectedInvoice.id} token={token} invoiceId={selectedInvoice.id} state={emailState} onStateChange={setEmailState} disabled={emailBusy} />}
                </div>
              ) : (
                <p className="mt-2 text-[13px] text-body">{selectedInvoice.status === 'paid' ? 'Invoice ini sudah lunas' : 'Invoice ini sudah dibatalkan'}, jadi email tagihan tidak dikirim lagi.</p>
              )}
              {selectedInvoice.status === 'pending' && emailPreview && <div className="mt-4">{emailPreview.logo_warning && <p role="status" className="mb-3 rounded-lg bg-amber-50 p-3 text-xs leading-5 text-amber-900 dark:bg-amber-950 dark:text-amber-200">{emailPreview.logo_warning}</p>}<p className="mb-2 text-[12px] text-body">Subjek: {emailPreview.subject}</p><iframe title="Preview email invoice" sandbox="" srcDoc={emailPreview.html} className="h-[520px] w-full rounded-xl border border-border bg-white" /></div>}
            </section>
            {checkoutLink && (
              <div className="border-t border-white/40 pt-4">
                <label htmlFor="checkout-link" className="text-[12px] font-medium text-body">Link pembayaran</label>
                <div className="mt-2 flex items-center gap-2">
                  <input id="checkout-link" readOnly value={checkoutLink.checkout_url} className="doc-field h-10 min-w-0 flex-1 rounded-[8px] border px-3 text-[12px] text-ink outline-none" />
                  <CopyButton text={checkoutLink.checkout_url} label="Salin link pembayaran" iconOnly />
                </div>
              </div>
            )}

            <ErrorMessage message={printError} />
            <div className="flex flex-wrap justify-end gap-2 border-t border-white/40 pt-4">
              <SubmitButton type="button" variant="secondary" onClick={handlePrint} disabled={isPrinting}>
                <Printer size={15} aria-hidden="true" /> {isPrinting ? 'Menyiapkan...' : 'Cetak'}
              </SubmitButton>
              {canMarkPaid && selectedInvoice.status === 'pending' && (
                <>
                  <SubmitButton write type="button" variant="secondary" onClick={() => handleCreateCheckout(selectedInvoice)} disabled={actionID === selectedInvoice.id}>
                    <Link2 size={15} /> {checkoutLink ? 'Buat Link Baru' : 'Buat Link Bayar'}
                  </SubmitButton>
                  <SubmitButton write type="button" onClick={() => handleMarkPaid(selectedInvoice)} disabled={actionID === selectedInvoice.id}>
                    {actionID === selectedInvoice.id ? 'Memproses...' : 'Tandai Sudah Dibayar'}
                  </SubmitButton>
                </>
              )}
            </div>
          </div>
        ) : null}
      </Modal>
      <ConfirmDialog
        open={markPaidConfirm.open}
        onClose={markPaidConfirm.close}
        onConfirm={() => { void confirmMarkPaid() }}
        title="Tandai invoice lunas?"
        description={<>Invoice <strong className="text-ink">{markPaidConfirm.target?.invoice_number}</strong> sebesar <strong className="text-ink">{formatCurrency(markPaidConfirm.target?.amount ?? 0)}</strong> atas nama {markPaidConfirm.target?.customer_name} akan dicatat lunas tanpa pembayaran online. Lakukan ini hanya jika dana sudah Anda terima.</>}
        confirmLabel="Tandai lunas"
        tone="primary"
        busy={markPaidConfirm.busy}
        error={markPaidConfirm.error}
      />
    </div>
  )
}
