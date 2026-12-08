import { useState, type ReactNode } from 'react'
import { Archive, ArchiveRestore, Copy, Check, Pencil, Plus, Trash2, Unlink } from 'lucide-react'
import ConfirmDialog from '../../../components/ui/ConfirmDialog'
import CatalogArchiveDialog, { type ArchiveTarget } from './CatalogArchiveDialog'
import Select from '../../../components/ui/Select'
import StatusStamp from '../../../components/ui/StatusStamp'
import { useConfirmAction } from '../../../hooks/useConfirmAction'
import { useAuth } from '../../../context/AuthContext'
import {
  ApiError,
  attachAddOn,
  createAddOn,
  createPlan,
  deletePlan,
  deleteProduct,
  detachAddOn,
  updateAddOn,
  updatePlan,
  updateProduct,
  type AddOn,
  type AddOnAttachmentKind,
  type Plan,
  type Service,
} from '../../../lib/api'
import {
  addOnUsage,
  attachableAddOns,
  attachmentLabels,
  isArchived,
  unusableAddOns,
  type CatalogGroup,
  type CatalogProduct,
  type QuickCreateResult,
} from '../../../lib/catalog'
import { billingCycleLabel, formatCurrency } from '../../../lib/format'
import AddOnFormModal from './AddOnFormModal'
import AttachAddOnModal from './AttachAddOnModal'
import PlanFormModal from './PlanFormModal'
import ProductFormModal from './ProductFormModal'
import { attachmentTone, dashedButton, iconButton, perCycle } from './catalogStyles'
import ErrorMessage, { NoticeMessage } from '../../../components/ui/ErrorMessage'
import { savedPricingNotice } from '../../../lib/pricingApproval'
import CatalogApprovalBadge from '../../../components/dashboard/CatalogApprovalBadge'
import { textButtonClass } from '../../../components/ui/buttonStyles'
import WriteButton from '../../../components/ui/WriteButton'

const dangerIcon = `${iconButton} hover:text-void dark:hover:text-red-300`
const linkButton = 'text-[13px] font-semibold text-brand hover:underline focus-visible:outline-2 focus-visible:outline-brand dark:text-indigo-300'
const dangerLink = textButtonClass('danger')
const subscribers = (count: number) => (count > 0 ? `${count} langganan berjalan` : 'Belum ada langganan')

interface ProductDetailProps {
  item: CatalogProduct
  group: CatalogGroup
  services: Service[]
  canWrite: boolean
  /** Rows the "Buat produk" form could not save. */
  notice: QuickCreateResult['failed']
  onDismissNotice: () => void
  onChanged: () => Promise<void>
  onDeleted: () => void
}

type Removal = { kind: 'plan'; plan: Plan } | { kind: 'product' }

function Section({ title, hint, children }: { title: string; hint: string; children: ReactNode }) {
  return (
    <section className="glass rounded-[12px] p-5" aria-label={title}>
      <h3 className="text-[15px] font-semibold text-ink">{title}</h3>
      <p className="mt-0.5 text-[13px] text-muted">{hint}</p>
      <div className="mt-4">{children}</div>
    </section>
  )
}

/** One product with everything sold under it: its prices and the add-ons it offers. */
export default function ProductDetail({ item, group, services, canWrite, notice, onDismissNotice, onChanged, onDeleted }: ProductDetailProps) {
  const { auth } = useAuth()
  const token = auth?.token ?? ''
  const { product, plans, addOns } = item
  const service = group.service
  const unusable = new Set(unusableAddOns(item).map((addOn) => addOn.id))
  const productArchived = isArchived(product)
  const livePlans = plans.filter((plan) => !isArchived(plan))

  const [editingProduct, setEditingProduct] = useState(false)
  const [planForm, setPlanForm] = useState<{ plan: Plan | null } | null>(null)
  const [addOnForm, setAddOnForm] = useState<{ addOn: AddOn | null } | null>(null)
  const [attaching, setAttaching] = useState(false)
  const [copied, setCopied] = useState<string | null>(null)
  const [message, setMessage] = useState<string | null>(null)
  const [pricingNotice, setPricingNotice] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const removal = useConfirmAction<Removal>()
  const detaching = useConfirmAction<AddOn>()
  const [archiving, setArchiving] = useState<ArchiveTarget | null>(null)

  async function copyId(plan: Plan) {
    try {
      await navigator.clipboard.writeText(plan.id)
      setCopied(plan.id)
      setMessage(null)
    } catch {
      setMessage(`Tidak dapat menyalin otomatis. ID plan "${plan.name}" adalah ${plan.id}.`)
    }
  }

  /** Runs a quick, reversible change (archive, attach, detach) and reports a failure above the sections. */
  async function quick(key: string, action: () => Promise<unknown>, failure: string) {
    setBusy(key)
    setMessage(null)
    try {
      await action()
      await onChanged()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.message : failure)
    } finally {
      setBusy(null)
    }
  }

  async function confirmRemoval() {
    await removal.run(async (target) => {
      if (target.kind === 'plan') await deletePlan(token, target.plan.id)
      else {
        await deleteProduct(token, product.id)
        onDeleted()
        return
      }
      await onChanged()
    }, 'Gagal menghapus.')
  }

  const target = removal.target
  const removalText =
    target?.kind === 'plan' ? (
      <>
        Plan <strong className="text-ink">{target.plan.name}</strong> akan dihapus.
      </>
    ) : (
      <>
        Produk <strong className="text-ink">{product.name}</strong> beserta {plans.length} plan-nya akan dihapus. Add-on tetap ada di layanan{' '}
        {service.name}.
      </>
    )

  return (
    <div id="catalog-detail" className="scroll-mt-6 space-y-5">
      <div className="glass rounded-[12px] p-5">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <p className="text-[12px] font-medium text-muted">{service.name}</p>
            <div className="mt-1 flex flex-wrap items-center gap-2">
              <h2 className="text-[20px] font-bold text-ink">{product.name}</h2>
              {productArchived ? (
                <StatusStamp tone="muted">Diarsipkan</StatusStamp>
              ) : (
                product.status !== 'active' && <StatusStamp tone="muted">Nonaktif</StatusStamp>
              )}
            </div>
            {product.description && <p className="mt-1.5 max-w-2xl text-[13px] text-body">{product.description}</p>}
            <p className="mt-2 text-[13px] text-muted">
              {livePlans.length} plan · {addOns.length} add-on · {subscribers(product.subscription_count)}
            </p>
          </div>
          {canWrite && (
            <div className="flex items-center gap-4">
              <WriteButton type="button" className={linkButton} onClick={() => setEditingProduct(true)}>
                Edit produk
              </WriteButton>
              <WriteButton
                type="button"
                className={linkButton}
                onClick={() => setArchiving({ kind: 'products', id: product.id, name: product.name, archived: productArchived })}
              >
                {productArchived ? 'Pulihkan' : 'Arsipkan'}
              </WriteButton>
              {product.subscription_count === 0 && (
                <WriteButton type="button" className={dangerLink} onClick={() => removal.ask({ kind: 'product' })}>
                  Hapus
                </WriteButton>
              )}
            </div>
          )}
        </div>
        {productArchived && (
          <p className="mt-3 rounded-[8px] bg-canvas px-3 py-2 text-[13px] text-body">
            Produk ini diarsipkan: tidak muncul di checkout dan tidak bisa dipilih untuk langganan baru. Langganan yang sudah berjalan tetap ditagih.
          </p>
        )}
      </div>

      {notice.length > 0 && (
        <div role="alert" className="rounded-[12px] border border-amber-300 bg-amber-50 p-4 text-[13px] text-amber-900 dark:border-amber-400/40 dark:bg-amber-400/10 dark:text-amber-100">
          <p className="font-semibold">Produk tersimpan, tapi sebagian isinya belum.</p>
          <ul className="mt-1.5 list-disc space-y-0.5 pl-5">
            {notice.map((row) => (
              <li key={`${row.kind}-${row.name}`}>
                {row.kind === 'plan' ? 'Plan' : 'Add-on'} {row.name}: {row.message}
              </li>
            ))}
          </ul>
          <p className="mt-1.5">Tambahkan lagi lewat tombol di bawah.</p>
          <button type="button" onClick={onDismissNotice} className="mt-2 font-semibold underline">
            Tutup pesan
          </button>
        </div>
      )}

      <ErrorMessage message={message} className="rounded-[8px] border border-red-200 bg-red-50 px-3 py-2 dark:border-red-400/30 dark:bg-red-400/10" />
      <NoticeMessage message={pricingNotice} />

      <Section title="Harga" hint="Setiap plan adalah satu pilihan harga. Pelanggan berlangganan ke salah satunya.">
        <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {plans.map((plan) => {
            const archived = isArchived(plan)
            return (
              <li
                key={plan.id}
                className={`flex flex-col rounded-[12px] border border-border p-4 ${archived ? 'border-dashed opacity-70' : ''}`}
                aria-label={`Plan ${plan.name}`}
              >
                <div className="flex items-start justify-between gap-2">
                  <p className="min-w-0 truncate text-[14px] font-semibold text-ink">{plan.name}</p>
                  <span className="flex shrink-0 flex-wrap justify-end gap-1.5">
                    <CatalogApprovalBadge item={plan} />
                    {archived && <StatusStamp tone="muted">Diarsipkan</StatusStamp>}
                  </span>
                </div>
                <p className="mt-2 flex flex-wrap items-baseline gap-x-1 text-ink">
                  <span className="text-[22px] font-bold tabular-nums">{formatCurrency(plan.price)}</span>
                  <span className="whitespace-nowrap text-[13px] text-muted">/ {perCycle[plan.billing_cycle] ?? plan.billing_cycle}</span>
                </p>
                <p className="mt-1 text-[12px] text-muted">{plan.trial_days > 0 ? `Trial ${plan.trial_days} hari` : 'Tanpa trial'}</p>
                <p className="mt-3 text-[13px] text-body">{subscribers(plan.subscription_count)}</p>
                <div className="mt-3 flex items-center gap-1 border-t border-border pt-3">
                  <button type="button" className={iconButton} onClick={() => void copyId(plan)} aria-label={`Salin ID plan ${plan.name}`} title="Salin ID plan">
                    {copied === plan.id ? <Check size={15} /> : <Copy size={15} />}
                  </button>
                  {canWrite && (
                    <>
                      {/* A plan refused by an admin can only be deleted. */}
                      {plan.approval_status !== 'rejected' && (
                        <>
                          <WriteButton type="button" className={iconButton} onClick={() => setPlanForm({ plan })} aria-label={`Edit plan ${plan.name}`} title="Edit">
                            <Pencil size={15} />
                          </WriteButton>
                          <WriteButton
                            type="button"
                            className={iconButton}
                            onClick={() => setArchiving({ kind: 'plans', id: plan.id, name: plan.name, archived })}
                            aria-label={`${archived ? 'Pulihkan' : 'Arsipkan'} plan ${plan.name}`}
                            title={archived ? 'Pulihkan' : 'Arsipkan'}
                          >
                            {archived ? <ArchiveRestore size={15} /> : <Archive size={15} />}
                          </WriteButton>
                        </>
                      )}
                      {plan.subscription_count === 0 && (
                        <WriteButton
                          type="button"
                          className={`${dangerIcon} ml-auto`}
                          onClick={() => removal.ask({ kind: 'plan', plan })}
                          aria-label={`Hapus plan ${plan.name}`}
                          title="Hapus"
                        >
                          <Trash2 size={15} />
                        </WriteButton>
                      )}
                    </>
                  )}
                </div>
              </li>
            )
          })}
          {canWrite && (
            <li>
              <WriteButton type="button" onClick={() => setPlanForm({ plan: null })} className={`${dashedButton} h-full min-h-[150px] w-full`}>
                <Plus size={16} aria-hidden="true" />
                Plan baru
              </WriteButton>
            </li>
          )}
        </ul>
        {plans.length === 0 && !canWrite && <p className="text-[13px] text-body">Belum ada plan.</p>}
        {livePlans.length === 0 && canWrite && (
          <p className="mt-3 text-[13px] text-body">Produk ini belum bisa dipilih untuk langganan sampai punya minimal satu plan aktif.</p>
        )}
      </Section>

      <Section title="Add-on" hint={`Tambahan berbayar dari layanan ${service.name}. Satu add-on bisa dipakai di beberapa produk.`}>
        {addOns.length === 0 ? (
          <p className="text-[13px] text-body">Belum ada add-on di produk ini.</p>
        ) : (
          <ul className="rounded-[12px] border border-border">
            {addOns.map(({ addOn, attachment }) => {
              const others = addOnUsage(group, addOn).filter((usage) => usage.product.id !== product.id)
              return (
                <li key={addOn.id} className="flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-border px-4 py-3 first:border-t-0" aria-label={`Add-on ${addOn.name}`}>
                  <div className="min-w-[180px] flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="text-[14px] font-medium text-ink">{addOn.name}</p>
                      {!canWrite && <StatusStamp tone={attachmentTone[attachment]}>{attachmentLabels[attachment]}</StatusStamp>}
                      {!addOn.visible_in_checkout && <StatusStamp tone="muted">Disembunyikan dari checkout</StatusStamp>}
                      <CatalogApprovalBadge item={addOn} />
                      {unusable.has(addOn.id) && (
                        <StatusStamp tone="waiting">Tidak ada plan {(billingCycleLabel[addOn.billing_cycle] ?? addOn.billing_cycle).toLowerCase()}</StatusStamp>
                      )}
                    </div>
                    <p className="mt-0.5 text-[12px] text-muted">
                      {formatCurrency(addOn.price)} / {perCycle[addOn.billing_cycle] ?? addOn.billing_cycle}
                      {others.length > 0 && ` · juga di ${others.map((usage) => usage.product.name).join(', ')}`}
                    </p>
                  </div>
                  {canWrite && (
                    <div className="flex items-center gap-1">
                      <div className="w-[136px]">
                        <Select
                          id={`attachment-${addOn.id}`}
                          label={`Cara ${addOn.name} ditawarkan`}
                          hideLabel
                          value={attachment}
                          disabled={busy === addOn.id}
                          onChange={(event) =>
                            void quick(addOn.id, () => attachAddOn(token, product.id, addOn.id, event.target.value as AddOnAttachmentKind), 'Gagal mengubah add-on.')
                          }
                        >
                          {(Object.keys(attachmentLabels) as AddOnAttachmentKind[]).map((kind) => (
                            <option key={kind} value={kind}>
                              {attachmentLabels[kind]}
                            </option>
                          ))}
                        </Select>
                      </div>
                      {addOn.approval_status !== 'rejected' && (
                        <WriteButton type="button" className={iconButton} onClick={() => setAddOnForm({ addOn })} aria-label={`Edit add-on ${addOn.name}`} title="Edit">
                          <Pencil size={15} />
                        </WriteButton>
                      )}
                      <WriteButton
                        type="button"
                        className={dangerIcon}
                        onClick={() => detaching.ask(addOn)}
                        aria-label={`Lepas add-on ${addOn.name} dari produk ini`}
                        title="Lepas dari produk ini"
                      >
                        <Unlink size={15} />
                      </WriteButton>
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        )}
        {canWrite && (
          <WriteButton type="button" onClick={() => setAttaching(true)} className={`${dashedButton} mt-3 w-full py-2.5`}>
            <Plus size={15} aria-hidden="true" />
            Tempel add-on
          </WriteButton>
        )}
      </Section>

      <ProductFormModal
        open={editingProduct}
        onClose={() => setEditingProduct(false)}
        product={product}
        services={services}
        onSubmit={async (values) => {
          await updateProduct(token, product.id, values)
          await onChanged()
        }}
      />
      <PlanFormModal
        open={Boolean(planForm)}
        onClose={() => setPlanForm(null)}
        plan={planForm?.plan ?? null}
        product={product}
        onSubmit={async (values) => {
          const payload = {
            product_id: product.id,
            name: values.name,
            price: Number(values.price),
            billing_cycle: values.billing_cycle,
            trial_days: Number(values.trial_days) || 0,
          }
          const saved = planForm?.plan ? await updatePlan(token, planForm.plan.id, payload) : await createPlan(token, payload)
          setPricingNotice(savedPricingNotice(saved))
          await onChanged()
        }}
      />
      <AttachAddOnModal
        open={attaching}
        onClose={() => setAttaching(false)}
        product={product}
        serviceName={service.name}
        choices={attachableAddOns(group, item)}
        onAttach={async (addOnId, attachment) => {
          await attachAddOn(token, product.id, addOnId, attachment)
          await onChanged()
        }}
        onCreateNew={() => {
          setAttaching(false)
          setAddOnForm({ addOn: null })
        }}
      />
      <AddOnFormModal
        open={Boolean(addOnForm)}
        onClose={() => setAddOnForm(null)}
        addOn={addOnForm?.addOn ?? null}
        serviceName={service.name}
        product={product}
        onSubmit={async (values) => {
          const payload = {
            name: values.name,
            price: Number(values.price),
            billing_cycle: values.billing_cycle,
            visible_in_checkout: values.visible_in_checkout,
          }
          const saved = addOnForm?.addOn
            ? await updateAddOn(token, addOnForm.addOn.id, payload)
            : await createAddOn(token, { ...payload, product_id: product.id, attachment: values.attachment })
          setPricingNotice(savedPricingNotice(saved))
          await onChanged()
        }}
      />
      <CatalogArchiveDialog target={archiving} onClose={() => setArchiving(null)} onDone={onChanged} />
      <ConfirmDialog
        open={detaching.open}
        onClose={detaching.close}
        onConfirm={() => {
          void detaching.run(async (addOn) => {
            await detachAddOn(token, product.id, addOn.id)
            await onChanged()
          }, 'Gagal melepas add-on.')
        }}
        tone="primary"
        title="Lepas add-on dari produk?"
        description={
          <>
            Add-on <strong className="text-ink">{detaching.target?.name}</strong> tidak lagi ditawarkan di produk{' '}
            <strong className="text-ink">{product.name}</strong>. Add-on tetap ada di layanan {service.name} dan bisa ditempel lagi kapan saja.
          </>
        }
        confirmLabel="Lepas"
        busy={detaching.busy}
        error={detaching.error}
      />
      <ConfirmDialog
        open={removal.open}
        onClose={removal.close}
        onConfirm={() => {
          void confirmRemoval()
        }}
        title={target?.kind === 'plan' ? 'Hapus plan?' : 'Hapus produk?'}
        description={<>{removalText} Tindakan ini tidak bisa dibatalkan. Jika hanya ingin berhenti menjualnya, pilih arsipkan.</>}
        confirmLabel="Hapus"
        busy={removal.busy}
        error={removal.error}
      />
    </div>
  )
}
