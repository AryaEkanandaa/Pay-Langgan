import { useState } from 'react'
import { Archive, ArchiveRestore, Pencil, Plus, Trash2 } from 'lucide-react'
import ConfirmDialog from '../../../components/ui/ConfirmDialog'
import StatusStamp from '../../../components/ui/StatusStamp'
import { useConfirmAction } from '../../../hooks/useConfirmAction'
import { useAuth } from '../../../context/AuthContext'
import { ApiError, createAddOn, deleteAddOn, setCatalogArchived, updateAddOn, type AddOn } from '../../../lib/api'
import { addOnUsage, attachmentLabels, isArchived, type CatalogGroup } from '../../../lib/catalog'
import { formatCurrency } from '../../../lib/format'
import AddOnFormModal from './AddOnFormModal'
import { attachmentTone, dashedButton, iconButton, perCycle } from './catalogStyles'
import ErrorMessage, { NoticeMessage } from '../../../components/ui/ErrorMessage'
import { savedPricingNotice } from '../../../lib/pricingApproval'
import CatalogApprovalBadge from '../../../components/dashboard/CatalogApprovalBadge'

interface ServiceAddOnsProps {
  group: CatalogGroup
  canWrite: boolean
  onChanged: () => Promise<void>
  onOpenProduct: (productId: string) => void
}

/** Every add-on of one service, with the products that offer it. */
export default function ServiceAddOns({ group, canWrite, onChanged, onOpenProduct }: ServiceAddOnsProps) {
  const { auth } = useAuth()
  const token = auth?.token ?? ''
  const [form, setForm] = useState<{ addOn: AddOn | null } | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [message, setMessage] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const removal = useConfirmAction<AddOn>()

  async function toggleArchive(addOn: AddOn) {
    setBusy(addOn.id)
    setMessage(null)
    try {
      await setCatalogArchived(token, 'add-ons', addOn.id, !isArchived(addOn))
      await onChanged()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.message : 'Gagal mengubah arsip add-on.')
    } finally {
      setBusy(null)
    }
  }

  return (
    <div id="catalog-detail" className="scroll-mt-6 space-y-5">
      <div className="glass rounded-[12px] p-5">
        <p className="text-[12px] font-medium text-muted">{group.service.name}</p>
        <h2 className="mt-1 text-[20px] font-bold text-ink">Add-on bersama</h2>
        <p className="mt-1.5 max-w-2xl text-[13px] text-body">
          Add-on dibuat sekali di layanan ini, lalu ditempel ke produk yang membutuhkannya sebagai wajib, disarankan, atau opsional.
        </p>
      </div>

      <ErrorMessage message={message} className="rounded-[8px] border border-red-200 bg-red-50 px-3 py-2 dark:border-red-400/30 dark:bg-red-400/10" />
      <NoticeMessage message={notice} />

      <section className="glass rounded-[12px] p-5" aria-label="Add-on layanan">
        {group.addOns.length === 0 ? (
          <p className="text-[13px] text-body">Belum ada add-on di layanan ini.</p>
        ) : (
          <ul className="rounded-[12px] border border-border">
            {group.addOns.map((addOn) => {
              const usage = addOnUsage(group, addOn)
              const archived = isArchived(addOn)
              return (
                <li key={addOn.id} className={`flex flex-wrap items-start gap-x-5 gap-y-2 border-t border-border px-4 py-3 first:border-t-0 ${archived ? 'opacity-70' : ''}`} aria-label={`Add-on ${addOn.name}`}>
                  <div className="min-w-[200px] flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="text-[14px] font-medium text-ink">{addOn.name}</p>
                      {archived && <StatusStamp tone="muted">Diarsipkan</StatusStamp>}
                      {!addOn.visible_in_checkout && <StatusStamp tone="muted">Disembunyikan dari checkout</StatusStamp>}
                      <CatalogApprovalBadge item={addOn} />
                    </div>
                    <p className="mt-0.5 text-[12px] text-muted">
                      {formatCurrency(addOn.price)} / {perCycle[addOn.billing_cycle] ?? addOn.billing_cycle}
                      {addOn.subscription_count > 0 && ` · ${addOn.subscription_count} langganan berjalan`}
                    </p>
                    {usage.length === 0 ? (
                      <p className="mt-1.5 text-[12px] text-muted">Belum ditempel ke produk mana pun.</p>
                    ) : (
                      <ul className="mt-1.5 flex flex-wrap gap-1.5" aria-label="Dipakai di produk">
                        {usage.map(({ product, attachment }) => (
                          <li key={product.id}>
                            <button
                              type="button"
                              onClick={() => onOpenProduct(product.id)}
                              className="inline-flex items-center gap-1.5 rounded-[8px] border border-border px-2 py-1 text-[12px] text-ink transition-colors hover:border-brand focus-visible:outline-2 focus-visible:outline-brand"
                            >
                              {product.name}
                              <StatusStamp tone={attachmentTone[attachment]}>{attachmentLabels[attachment]}</StatusStamp>
                            </button>
                          </li>
                        ))}
                      </ul>
                    )}
                  </div>
                  {canWrite && (
                    <div className="flex items-center gap-1">
                      {/* An add-on refused by an admin can only be deleted. */}
                      {addOn.approval_status !== 'rejected' && (
                        <>
                          <button type="button" className={iconButton} onClick={() => setForm({ addOn })} aria-label={`Edit add-on ${addOn.name}`} title="Edit">
                            <Pencil size={15} />
                          </button>
                          <button
                            type="button"
                            className={iconButton}
                            disabled={busy === addOn.id}
                            onClick={() => void toggleArchive(addOn)}
                            aria-label={`${archived ? 'Pulihkan' : 'Arsipkan'} add-on ${addOn.name}`}
                            title={archived ? 'Pulihkan' : 'Arsipkan'}
                          >
                            {archived ? <ArchiveRestore size={15} /> : <Archive size={15} />}
                          </button>
                        </>
                      )}
                      {addOn.subscription_count === 0 && (
                        <button
                          type="button"
                          className={`${iconButton} hover:text-void dark:hover:text-red-300`}
                          onClick={() => removal.ask(addOn)}
                          aria-label={`Hapus add-on ${addOn.name}`}
                          title="Hapus"
                        >
                          <Trash2 size={15} />
                        </button>
                      )}
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        )}
        {canWrite && (
          <button type="button" onClick={() => setForm({ addOn: null })} className={`${dashedButton} mt-3 w-full py-2.5`}>
            <Plus size={15} aria-hidden="true" />
            Add-on baru
          </button>
        )}
      </section>

      <AddOnFormModal
        open={Boolean(form)}
        onClose={() => setForm(null)}
        addOn={form?.addOn ?? null}
        serviceName={group.service.name}
        onSubmit={async (values) => {
          const payload = {
            name: values.name,
            price: Number(values.price),
            billing_cycle: values.billing_cycle,
            visible_in_checkout: values.visible_in_checkout,
          }
          const saved = form?.addOn ? await updateAddOn(token, form.addOn.id, payload) : await createAddOn(token, { ...payload, service_id: group.service.id })
          setNotice(savedPricingNotice(saved))
          await onChanged()
        }}
      />
      <ConfirmDialog
        open={removal.open}
        onClose={removal.close}
        onConfirm={() => {
          void removal.run(async (addOn) => {
            await deleteAddOn(token, addOn.id)
            await onChanged()
          }, 'Gagal menghapus add-on.')
        }}
        title="Hapus add-on?"
        description={
          <>
            Add-on <strong className="text-ink">{removal.target?.name}</strong> akan dihapus dari layanan dan dari{' '}
            {removal.target?.attachments.length ?? 0} produk yang memakainya. Tindakan ini tidak bisa dibatalkan.
          </>
        }
        confirmLabel="Hapus"
        busy={removal.busy}
        error={removal.error}
      />
    </div>
  )
}
