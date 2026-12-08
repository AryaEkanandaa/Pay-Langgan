import { useCallback, useMemo } from 'react'
import { useAuth } from '../../context/AuthContext'
import InvoiceAppearanceEditor, { type InvoiceIssuerSource } from '../../components/invoice/InvoiceAppearanceEditor'
import { getMyBusiness, previewInvoiceAppearance, removeBusinessLogo, updateMyBusiness, uploadBusinessLogo, type JSONMap } from '../../lib/api'
import type { EmailCopyKind } from '../../lib/emailCopy'

/** The business's invoices to its customers: identity, design and emails. */
export default function InvoiceCustomizationPage() {
  const { auth } = useAuth()
  const token = auth?.token ?? ''
  const source = useMemo<InvoiceIssuerSource>(() => ({
    load: () => getMyBusiness(token),
    // Other business settings in meta are kept as they are.
    save: async (_name, invoice) => {
      const business = await getMyBusiness(token)
      return updateMyBusiness(token, { meta: { ...(business.meta ?? {}), invoice } })
    },
    uploadLogo: (file) => uploadBusinessLogo(token, file),
    removeLogo: () => removeBusinessLogo(token),
  }), [token])
  const emailPreview = useCallback(
    (settings: JSONMap, kind: EmailCopyKind, signal: AbortSignal) => previewInvoiceAppearance(token, settings, kind, signal),
    [token],
  )

  if (!auth) return null
  return (
    <InvoiceAppearanceEditor
      source={source}
      back={{ to: '/dashboard/pengaturan', label: 'Kembali ke Pengaturan Bisnis' }}
      title="Tampilan Invoice"
      description="Atur identitas, desain dokumen, dan email yang diterima pelanggan bisnis Anda."
      identityTitle="Identitas bisnis"
      emailPreview={emailPreview}
    />
  )
}
