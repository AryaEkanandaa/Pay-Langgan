import { Navigate, useLocation } from 'react-router-dom'

/**
 * Xendit returns the payer to /dashboard/tagihan-platform. After 3DS the query
 * carries token_request_id: continue on the payment page so the session can
 * finish there. Anything else lands on the billing section of the settings.
 */
export default function PlatformBillingRedirect() {
  const location = useLocation()
  const params = new URLSearchParams(location.search)
  if (params.has('token_request_id')) {
    return <Navigate replace to={{ pathname: '/dashboard/bayar-paylanggan', search: location.search }} />
  }
  return <Navigate replace to={{ pathname: '/dashboard/pengaturan', search: location.search, hash: '#langganan-tagihan' }} />
}
