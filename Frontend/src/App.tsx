import { Suspense, type ReactNode } from 'react'
import { Routes, Route, Navigate } from 'react-router-dom'
import AuthPage from './pages/AuthPage'
import RequireAuth from './routes/RequireAuth'
import RequireGuest from './routes/RequireGuest'
import RequireRole from './routes/RequireRole'
import DashboardLayout from './components/layout/DashboardLayout'
import { lazyPage } from './lib/lazyPage'

const Home = lazyPage(() => import('./pages/Home'))
const ForgotPassword = lazyPage(() => import('./pages/ForgotPassword'))
const ResetPassword = lazyPage(() => import('./pages/ResetPassword'))
const DashboardIndex = lazyPage(() => import('./routes/DashboardIndex'))
const PelangganPage = lazyPage(() => import('./pages/dashboard/PelangganPage'))
const LanggananPage = lazyPage(() => import('./pages/dashboard/LanggananPage'))
const KatalogPage = lazyPage(() => import('./pages/dashboard/KatalogPage'))
const CatalogServicesPage = lazyPage(() => import('./pages/dashboard/catalog/CatalogServicesPage'))
const CatalogProductsPage = lazyPage(() => import('./pages/dashboard/catalog/CatalogProductsPage'))
const CatalogPlansPage = lazyPage(() => import('./pages/dashboard/catalog/CatalogPlansPage'))
const CatalogAddOnsPage = lazyPage(() => import('./pages/dashboard/catalog/CatalogAddOnsPage'))
const KuponPage = lazyPage(() => import('./pages/dashboard/KuponPage'))
const PersetujuanHargaPage = lazyPage(() => import('./pages/dashboard/PersetujuanHargaPage'))
const PengaturanPage = lazyPage(() => import('./pages/dashboard/PengaturanPage'))
const PlatformAdminPage = lazyPage(() => import('./pages/dashboard/PlatformAdminPage'))
const PlatformBusinessesPage = lazyPage(() => import('./pages/platform/PlatformBusinessesPage'))
const PlatformBusinessDetailPage = lazyPage(() => import('./pages/platform/PlatformBusinessDetailPage'))
const PlatformInvoicesPage = lazyPage(() => import('./pages/platform/PlatformInvoicesPage'))
const PlatformChargesPage = lazyPage(() => import('./pages/platform/PlatformChargesPage'))
const PlatformHealthPage = lazyPage(() => import('./pages/platform/PlatformHealthPage'))
const PlatformActivityPage = lazyPage(() => import('./pages/platform/PlatformActivityPage'))
const PlatformTeamPage = lazyPage(() => import('./pages/platform/PlatformTeamPage'))
const PlatformPlansPage = lazyPage(() => import('./pages/platform/PlatformPlansPage'))
const PlatformInvoiceSettingsPage = lazyPage(() => import('./pages/platform/PlatformInvoiceSettingsPage'))
const PlatformPaymentGatewayPage = lazyPage(() => import('./pages/platform/PlatformPaymentGatewayPage'))
const WelcomePage = lazyPage(() => import('./pages/dashboard/WelcomePage'))
const InvoicePage = lazyPage(() => import('./pages/dashboard/InvoicePage'))
const InvoiceCustomizationPage = lazyPage(() => import('./pages/dashboard/InvoiceCustomizationPage'))
const PlatformBillingRedirect = lazyPage(() => import('./routes/PlatformBillingRedirect'))
const PlatformCheckoutPage = lazyPage(() => import('./pages/PlatformCheckoutPage'))
const IntegrationKeysPage = lazyPage(() => import('./pages/dashboard/IntegrationKeysPage'))
const PaymentGatewayPage = lazyPage(() => import('./pages/dashboard/PaymentGatewayPage'))
const WebhookLogsPage = lazyPage(() => import('./pages/dashboard/WebhookLogsPage'))
const CustomerEmailPage = lazyPage(() => import('./pages/dashboard/CustomerEmailPage'))
const PembayaranPage = lazyPage(() => import('./pages/dashboard/PembayaranPage'))
const AktivitasPage = lazyPage(() => import('./pages/dashboard/AktivitasPage'))
const NotFound = lazyPage(() => import('./pages/NotFound'))
const CheckoutPage = lazyPage(() => import('./pages/CheckoutPage'))
const CustomerPortalPage = lazyPage(() => import('./pages/CustomerPortalPage'))

// Pages are loaded on demand so the first visit (home, login, checkout) only
// downloads what it shows.
function page(element: ReactNode, label = 'Memuat halaman...') {
  return <Suspense fallback={<p className="p-6 text-body">{label}</p>}>{element}</Suspense>
}

function App() {
  return (
    <Routes>
      <Route path="/" element={page(<Home />)} />
      <Route path="/forgot-password" element={page(<ForgotPassword />)} />
      <Route path="/reset-password" element={page(<ResetPassword />)} />
      <Route path="/portal/:site" element={page(<CustomerPortalPage />, 'Memuat portal pelanggan...')} />
      <Route path="/checkout/embed" element={page(<CheckoutPage />, 'Memuat checkout...')} />
      <Route path="/checkout/:token" element={page(<CheckoutPage />, 'Memuat checkout...')} />

      <Route element={<RequireGuest />}>
        <Route path="/login" element={<AuthPage />} />
        <Route path="/register" element={<AuthPage />} />
      </Route>

      <Route element={<RequireAuth />}>
        {/* Full-page checkout, outside the dashboard menu like the customer checkout. */}
        <Route element={<RequireRole roles={['admin']} fallback="/dashboard" />}>
          <Route path="/dashboard/bayar-paylanggan" element={page(<PlatformCheckoutPage />, 'Memuat pembayaran...')} />
        </Route>
        <Route path="/dashboard" element={<DashboardLayout />}>
          <Route element={<RequireRole roles={['super_admin']} fallback="/dashboard" />}>
            <Route path="platform" element={page(<PlatformAdminPage />)} />
            <Route path="platform/bisnis" element={page(<PlatformBusinessesPage />)} />
            <Route path="platform/bisnis/:id" element={page(<PlatformBusinessDetailPage />)} />
            <Route path="platform/tagihan" element={page(<PlatformInvoicesPage />)} />
            <Route path="platform/pembayaran" element={page(<PlatformChargesPage />)} />
            <Route path="platform/kesehatan" element={page(<PlatformHealthPage />)} />
            <Route path="platform/aktivitas" element={page(<PlatformActivityPage />)} />
            <Route path="platform/tim" element={page(<PlatformTeamPage />)} />
            <Route path="platform/paket" element={page(<PlatformPlansPage />)} />
            <Route path="platform/tampilan-invoice" element={page(<PlatformInvoiceSettingsPage />)} />
            <Route path="platform/payment-gateway" element={page(<PlatformPaymentGatewayPage />)} />
          </Route>
          <Route index element={page(<DashboardIndex />)} />
          <Route element={<RequireRole roles={['admin']} fallback="/dashboard" />}>
            <Route path="mulai" element={page(<WelcomePage />)} />
          </Route>
          <Route element={<RequireRole roles={['admin', 'sales']} fallback="/dashboard" />}>
            <Route path="langganan" element={page(<LanggananPage />)} />
            <Route path="katalog" element={page(<KatalogPage />)} />
            <Route path="katalog/layanan" element={page(<CatalogServicesPage />)} />
            <Route path="katalog/produk" element={page(<CatalogProductsPage />)} />
            <Route path="katalog/plan" element={page(<CatalogPlansPage />)} />
            <Route path="katalog/add-on" element={page(<CatalogAddOnsPage />)} />
            <Route path="kupon" element={page(<KuponPage />)} />
            <Route path="persetujuan-harga" element={page(<PersetujuanHargaPage />)} />
          </Route>
          <Route element={<RequireRole roles={['admin', 'sales', 'finance']} fallback="/dashboard" />}>
            <Route path="pelanggan" element={page(<PelangganPage />)} />
            <Route path="invoices" element={page(<InvoicePage />)} />
            <Route path="email-pelanggan" element={page(<CustomerEmailPage />)} />
          </Route>
          <Route element={<RequireRole roles={['admin', 'finance']} fallback="/dashboard" />}>
            <Route path="pembayaran" element={page(<PembayaranPage />)} />
            <Route path="aktivitas" element={page(<AktivitasPage />)} />
          </Route>
          <Route element={<RequireRole roles={['admin']} fallback="/dashboard" />}>
			<Route path="tagihan-platform" element={page(<PlatformBillingRedirect />)} />
            <Route path="tagihan" element={page(<PlatformBillingRedirect />)} />
            <Route path="pengaturan" element={page(<PengaturanPage />)} />
            <Route path="pengaturan/payment-gateway" element={page(<PaymentGatewayPage />)} />
            <Route path="webhook-logs" element={page(<WebhookLogsPage />)} />
            <Route path="pengaturan/webhook-logs" element={<Navigate to="/dashboard/webhook-logs" replace />} />
            <Route path="integrasi" element={page(<IntegrationKeysPage />)} />
            <Route path="pengaturan/invoice" element={page(<InvoiceCustomizationPage />)} />
          </Route>
        </Route>
      </Route>

      <Route path="*" element={page(<NotFound />)} />
    </Routes>
  )
}

export default App
