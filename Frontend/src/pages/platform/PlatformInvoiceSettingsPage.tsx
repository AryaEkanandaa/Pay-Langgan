import { useMemo } from 'react'
import { useAuth } from '../../context/AuthContext'
import InvoiceAppearanceEditor, { type InvoiceIssuerSource } from '../../components/invoice/InvoiceAppearanceEditor'
import { getPlatformInvoiceSettings, removePlatformLogo, updatePlatformInvoiceSettings, uploadPlatformLogo } from '../../lib/api'
import { platformInvoicePrint } from '../../lib/platformInvoice'

// An example invoice to a business, drawn with the settings being edited.
function samplePlatformInvoice() {
  const day = 24 * 60 * 60 * 1000
  const now = Date.now()
  const start = new Date(now).toISOString()
  return platformInvoicePrint({
    seller: { name: 'PayLanggan', meta: {} },
    invoice: {
      id: 'c0e7a5b1-0000-4000-8000-000000000000', amount: 300000, status: 'pending',
      period_start: start, period_end: new Date(now + 30 * day).toISOString(), due_date: new Date(now + 7 * day).toISOString(),
      paid_at: null, created_at: start, plan_name: 'PayLanggan Bulanan',
      business_name: 'PT Contoh Bisnis', business_email: 'admin@contoh.co.id',
      business_address: 'Jl. Contoh No. 1, Jakarta', business_tax_id: '01.234.567.8-901.000',
    },
  })
}

/** PayLanggan's invoices to businesses: biller identity and document design. */
export default function PlatformInvoiceSettingsPage() {
  const { auth } = useAuth()
  const token = auth?.token ?? ''
  const source = useMemo<InvoiceIssuerSource>(() => ({
    load: () => getPlatformInvoiceSettings(token),
    save: (name, invoice) => updatePlatformInvoiceSettings(token, { name, meta: { invoice } }),
    uploadLogo: (file) => uploadPlatformLogo(token, file),
    removeLogo: () => removePlatformLogo(token),
  }), [token])
  const sample = useMemo(samplePlatformInvoice, [])

  if (!auth) return null
  return (
    <InvoiceAppearanceEditor
      source={source}
      title="Tampilan Invoice PayLanggan"
      description="Identitas penagih dan desain invoice langganan PayLanggan yang dicetak bisnis dari halaman tagihannya."
      identityTitle="Identitas penagih"
      editableName
      sample={sample.invoice}
      printOptions={sample.options}
    />
  )
}
