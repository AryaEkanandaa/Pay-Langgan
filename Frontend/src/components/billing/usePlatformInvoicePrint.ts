import { useState } from 'react'
import { ApiError, type PlatformInvoiceDocument } from '../../lib/api'
import { platformInvoicePrint } from '../../lib/platformInvoice'
import { printInvoiceDocument } from '../../lib/printInvoice'

/**
 * Prints a platform invoice with the business invoice layout and PayLanggan's
 * invoice settings. load fetches the document for the caller's console.
 */
export function usePlatformInvoicePrint(load: (id: string) => Promise<PlatformInvoiceDocument>) {
  const [printingId, setPrintingId] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  async function print(id: string) {
    if (printingId) return
    setPrintingId(id)
    setError(null)
    try {
      const { invoice, issuer, options } = platformInvoicePrint(await load(id))
      await printInvoiceDocument(invoice, issuer, options)
    } catch (err) {
      setError(err instanceof ApiError || err instanceof Error ? err.message : 'Invoice belum dapat dicetak.')
    } finally {
      setPrintingId(null)
    }
  }

  return { print, printingId, error }
}
