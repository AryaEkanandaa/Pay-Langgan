import type { EmailCopyKind } from './emailCopy'
import type { CouponDuration } from './couponDuration'
// VITE_API_URL is required for production builds (checked in vite.config.ts);
// the localhost fallback only applies to `npm run dev`.
export const API_BASE_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080').replace(/\/+$/, '')

/** Fired when an authenticated request returns 401, so the app can sign out. */
export const UNAUTHORIZED_EVENT = 'paylanggan:unauthorized'
/** Fired when the API refuses a change because the business's PayLanggan account is inactive. */
export const PLATFORM_INACTIVE_EVENT = 'paylanggan:platform-inactive'
const REQUEST_TIMEOUT_MS = 30_000

export interface WebhookLogDTO {
  id: string; provider: string; event_type: string; reference_id: string
  status: 'accepted' | 'duplicate' | 'failed'; http_status: number; error_code: string
  duration_ms: number; received_at: string; processed: boolean
}
export interface WebhookLogPageDTO { items: WebhookLogDTO[]; total: number; page: number; limit: number }
export async function getWebhookLogs(token: string, page: number, provider: string, status: string, signal?: AbortSignal) {
  const { data } = await request<WebhookLogPageDTO>('/api/v1/settings/webhook-logs', { token, signal, query: { page, provider, status } })
  return data
}

export interface WebhookUnreadDTO { count: number; last_seen_at: string; checked_at: string }
export async function getNewWebhookCount(token: string, signal?: AbortSignal) {
  const { data } = await request<WebhookUnreadDTO>('/api/v1/settings/webhook-logs/new-count', { token, signal })
  return data
}
export async function markWebhookLogsSeen(token: string, through: string, signal?: AbortSignal) {
  const { data } = await request<WebhookUnreadDTO>('/api/v1/settings/webhook-logs/seen', { token, signal, method: 'POST', body: { seen_through: through } })
  return data
}

/** Numbers in the sidebar. A count the role cannot open is 0. */
export interface NotificationCountsDTO {
  /** Price approvals waiting for an admin. */
  approvals: number
  /** Activity by other members since the user last opened Aktivitas. */
  activity: number
  /** Webhook logs since the user last opened Webhook logs. */
  webhooks: number
  checked_at: string
}
export async function getNotificationCounts(token: string, signal?: AbortSignal) {
  const { data } = await request<NotificationCountsDTO>('/api/v1/notifications/counts', { token, signal })
  return data
}
export async function markActivitySeen(token: string, through: string, signal?: AbortSignal) {
  const { data } = await request<NotificationCountsDTO>('/api/v1/audit-logs/seen', { token, signal, method: 'POST', body: { seen_through: through } })
  return data
}

export class ApiError extends Error {
  /** HTTP status, or 0 when the server could not be reached. */
  readonly status: number
  /** Machine-readable reason sent by the API, such as "platform_inactive". */
  readonly code?: string

  constructor(message: string, status = 0, code?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

/** Aborts when the caller aborts or after the timeout, whichever comes first. */
function withTimeout(signal: AbortSignal | undefined, ms: number) {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(new DOMException('timeout', 'TimeoutError')), ms)
  const onAbort = () => controller.abort(signal?.reason)
  if (signal) {
    if (signal.aborted) controller.abort(signal.reason)
    else signal.addEventListener('abort', onAbort, { once: true })
  }
  return {
    signal: controller.signal,
    timedOut: () => controller.signal.reason instanceof DOMException && controller.signal.reason.name === 'TimeoutError',
    done: () => {
      clearTimeout(timer)
      signal?.removeEventListener('abort', onAbort)
    },
  }
}

export type CustomerEmailKind = 'invoice_issued' | 'payment_succeeded' | 'payment_failed' | 'trial_started' | 'trial_ending' | 'invoice_due'
export type CustomerEmailStatus = 'queued' | 'sending' | 'sent' | 'previewed' | 'failed' | 'cancelled'
export interface CustomerEmailLog {
  id: string; source: 'invoice' | 'checkout'; kind: CustomerEmailKind; invoice_id: string | null
  customer_name: string; recipient: string; status: CustomerEmailStatus; attempts: number
  last_error?: string; created_at: string; sent_at?: string
}
export interface CustomerEmailPage { items: CustomerEmailLog[]; total: number; page: number; limit: number; mode: string }
export interface EmailReminderPreferences { enabled: boolean; enabled_at?: string }
export async function getCustomerEmailHistory(token: string, page: number, status: string, kind: string, search: string, signal?: AbortSignal) {
  const { data } = await request<CustomerEmailPage>('/api/v1/email-history', { token, signal, query: { page, status, kind, search } }); return data
}
// liftEmailSuppression lets email reach a recipient blocked after a bounce (admin).
export async function liftEmailSuppression(token: string, item: CustomerEmailLog) {
  await request<null>(`/api/v1/email-history/${item.source}/${item.id}/suppression`, { token, method: 'DELETE' })
}
export async function retryCustomerEmail(token: string, item: CustomerEmailLog) {
  await request<null>(`/api/v1/email-history/${item.source}/${item.id}/retry`, { token, method: 'POST' })
}
export async function getCustomerEmailPreview(token: string, item: CustomerEmailLog, signal?: AbortSignal) {
  const { data } = await request<{ subject: string; html: string }>(`/api/v1/email-history/${item.source}/${item.id}/preview`, { token, signal }); return data
}
export async function getEmailReminderPreferences(token: string, signal?: AbortSignal) {
  const { data } = await request<EmailReminderPreferences>('/api/v1/email-reminders', { token, signal }); return data
}
export async function setEmailReminderPreferences(token: string, enabled: boolean) {
  const { data } = await request<EmailReminderPreferences>('/api/v1/email-reminders', { token, method: 'PUT', body: { enabled } }); return data
}

export async function requestPasswordReset(email: string, signal?: AbortSignal) {
  await request<null>('/api/v1/forgot-password', { method: 'POST', body: { email }, signal })
}

export async function resetPassword(token: string, password: string, confirmation: string, signal?: AbortSignal) {
  await request<null>('/api/v1/reset-password', { method: 'POST', body: { token, password, password_confirmation: confirmation }, signal })
}

interface ApiEnvelope<T> {
  success: boolean
  message: string
  data?: T
  error?: string
  meta?: { page: number; limit: number; total: number }
}

interface RequestOptions {
  signal?: AbortSignal
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  token?: string
  body?: unknown
  query?: Record<string, string | number | undefined>
  cache?: RequestCache
  /** False for a token that is not the dashboard session, such as the customer portal's. */
  signOutOnUnauthorized?: boolean
}

async function request<T>(
  path: string,
  options: RequestOptions = {},
): Promise<{ data: T; meta?: ApiEnvelope<T>['meta'] }> {
  const { method = 'GET', token, body, query } = options

  const url = new URL(`${API_BASE_URL}${path}`)
  if (query) {
    Object.entries(query).forEach(([key, value]) => {
      if (value !== undefined && value !== '') url.searchParams.set(key, String(value))
    })
  }

  const headers: Record<string, string> = {}
  const isForm = body instanceof FormData
  if (body !== undefined && !isForm) headers['Content-Type'] = 'application/json'
  if (token) headers['Authorization'] = `Bearer ${token}`

  const timeout = withTimeout(options.signal, REQUEST_TIMEOUT_MS)
  let res: Response
  let json: ApiEnvelope<T> | null
  try {
    res = await fetch(url.toString(), {
      signal: timeout.signal,
      method,
      headers,
      cache: options.cache,
      body: isForm ? body : body !== undefined ? JSON.stringify(body) : undefined,
    })
    json = (await res.json().catch(() => null)) as ApiEnvelope<T> | null
  } catch (err) {
    if (timeout.timedOut()) throw new ApiError('Server tidak merespons. Periksa koneksi lalu coba lagi.')
    // Let callers recognise their own cancellation (AbortError) as before.
    if (options.signal?.aborted) throw err
    throw new ApiError('Tidak dapat terhubung ke server. Periksa koneksi lalu coba lagi.')
  } finally {
    timeout.done()
  }

  if (!res.ok || !json?.success) {
    if (res.status === 401 && token && options.signOutOnUnauthorized !== false) {
      // The session expired or was revoked: sign out everywhere in the app.
      window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
      throw new ApiError('Sesi Anda telah berakhir. Silakan masuk kembali.', 401)
    }
    // Many 500 responses still carry an English text from the server
    // ("failed to retrieve customers"); show one Indonesian sentence instead.
    if (res.status === 500) throw new ApiError('Terjadi kesalahan di server. Coba lagi beberapa saat lagi.', 500)
    if (json?.error === 'platform_inactive') {
      window.dispatchEvent(new Event(PLATFORM_INACTIVE_EVENT))
      throw new ApiError(json.message || 'Akun PayLanggan Anda tidak aktif.', res.status, json.error)
    }
    throw new ApiError(json?.error || json?.message || 'Terjadi kesalahan, coba lagi.', res.status)
  }

  return { data: json.data as T, meta: json.meta }
}

export type UserRole = 'super_admin' | 'admin' | 'sales' | 'finance'

export interface UserDTO {
  id: string
  business_id: string
  name: string
  email: string
  role: UserRole
  /** False once an admin revoked this member's access. */
  active?: boolean
  deactivated_at?: string | null
}

export interface BusinessDTO {
  id: string
  name: string
  status: string
  meta?: JSONMap | null
}

export interface LoginPayload {
  email: string
  password: string
  /** Authenticator app code; the API asks for it (HTTP 428) for a Super Admin. */
  totp_code?: string
}

export interface LoginResult {
  token: string
  user: UserDTO
}

export interface SignupPayload {
  business_name: string
  name: string
  email: string
  password: string
}

export interface SignupResult {
  token: string
  user: UserDTO
  business: BusinessDTO
}

export async function login(payload: LoginPayload) {
  const { data } = await request<LoginResult>('/api/v1/login', { method: 'POST', body: payload })
  return data
}

/** Ends this device's session on the server, or every session of the user when all is true. */
export async function logoutSession(token: string, all = false) {
  await request<null>('/api/v1/logout', { method: 'POST', token, body: { all }, signOutOnUnauthorized: false })
}

export async function signup(payload: SignupPayload) {
  const { data } = await request<SignupResult>('/api/v1/signup', {
    method: 'POST',
    body: payload,
  })
  return data
}

export interface BusinessUpdatePayload {
  name?: string
  meta?: JSONMap | null
}

export async function getMyBusiness(token: string) {
  const { data } = await request<BusinessDTO>('/api/v1/businesses/me', { token })
  return data
}

export async function updateMyBusiness(token: string, payload: BusinessUpdatePayload) {
  await request<null>('/api/v1/businesses/me', { method: 'PUT', token, body: payload })
  return getMyBusiness(token)
}

export interface BusinessLogoDTO {
  logo_url: string
  logo_width: number
  logo_height: number
}

// The logo is resized, stored and saved to the invoice settings right away.
export async function uploadBusinessLogo(token: string, file: File) {
  const form = new FormData()
  form.append('logo', file)
  const { data } = await request<BusinessLogoDTO>('/api/v1/businesses/me/logo', { method: 'POST', token, body: form })
  return data
}

export async function removeBusinessLogo(token: string) {
  await request<null>('/api/v1/businesses/me/logo', { method: 'DELETE', token })
}

export interface BusinessPaymentGatewayDTO {
  provider: 'xendit' | 'midtrans'
  environment: 'sandbox' | 'production'
  configured_at: string
  updated_at: string
  verified_at: string | null
  account_label?: string
  webhook_url: string
  status: 'configured' | 'verified'
}

export interface BusinessPaymentGatewayInput {
  provider: 'xendit' | 'midtrans'
  environment: 'sandbox' | 'production'
  xendit_secret_key?: string
  xendit_callback_token?: string
  midtrans_merchant_id?: string
  midtrans_client_key?: string
  midtrans_server_key?: string
  midtrans_signature_key?: string
}

export interface IntegrationKey {
  id: string
  name: string
  created_at: string
  revoked_at?: string | null
}

export interface CreatedIntegrationKey extends IntegrationKey {
  secret_key: string
}

export async function listIntegrationKeys(token: string) {
  const { data } = await request<IntegrationKey[]>('/api/v1/integrations/keys', { token })
  return data ?? []
}

export async function createIntegrationKey(token: string, name: string) {
  const { data } = await request<CreatedIntegrationKey>('/api/v1/integrations/keys', {
    method: 'POST', token, body: { name },
  })
  return data
}

export async function revokeIntegrationKey(token: string, id: string) {
  await request<{ revoked: boolean }>(`/api/v1/integrations/keys/${id}`, { method: 'DELETE', token })
}

export interface EmbedSite {
  id: string
  public_id: string
  /** Registered website, e.g. https://tokoanda.com; empty when not set. */
  origin: string
  created_at: string
  revoked_at?: string | null
  /** Latest time paylanggan.js was seen running on the registered website. */
  last_seen_at: string | null
  /** Checkout buttons found on that page. */
  checkout_buttons: number | null
  install_status: 'installed' | 'not_seen'
}

export async function listEmbedSites(token: string) {
  return (await request<EmbedSite[]>('/api/v1/integrations/embed-sites', { token })).data ?? []
}

export async function createEmbedSite(token: string, payload: { name?: string; origin?: string } = {}) {
  return (await request<EmbedSite>('/api/v1/integrations/embed-sites', { method: 'POST', token, body: payload })).data
}

/** Registers the website the script is installed on ("" clears it). */
export async function updateEmbedSiteOrigin(token: string, id: string, origin: string) {
  return (await request<EmbedSite>(`/api/v1/integrations/embed-sites/${encodeURIComponent(id)}`, { method: 'PATCH', token, body: { origin } })).data
}

export async function revokeEmbedSite(token: string, id: string) {
  await request<{ revoked: boolean }>(`/api/v1/integrations/embed-sites/${id}`, { method: 'DELETE', token })
}

export interface CreateStaffPayload {
  name: string
  email: string
  password: string
  role: 'sales' | 'finance'
}

export async function listBusinessUsers(token: string) {
  const { data } = await request<UserDTO[]>('/api/v1/users', { token })
  return data ?? []
}

export async function createStaffUser(token: string, payload: CreateStaffPayload) {
  const { data } = await request<UserDTO>('/api/v1/users', {
    method: 'POST',
    token,
    body: payload,
  })
  return data
}

export type TeamRole = 'admin' | 'sales' | 'finance'

/** Changes a team member's role. The member must sign in again afterwards. */
export async function updateUserRole(token: string, id: string, role: TeamRole) {
  return (await request<UserDTO>(`/api/v1/users/${encodeURIComponent(id)}`, { method: 'PATCH', token, body: { role } })).data
}

/** Revokes a team member's access: they are signed out and cannot sign in again. */
export async function deactivateUser(token: string, id: string) {
  return (await request<UserDTO>(`/api/v1/users/${encodeURIComponent(id)}/deactivate`, { method: 'POST', token })).data
}

export type CustomerStatus = 'active' | 'trial' | 'prospect' | 'inactive'

export interface Customer {
  status?: CustomerStatus
  id: string
  business_id: string
  name: string
  email: string | null
  contact: string | null
  created_at: string
  /** Set while the customer is archived: hidden from lists and pickers, no new subscriptions. */
  archived_at?: string | null
}

/** '' = not archived (default), 'only' = archived only, 'all' = both. */
export type CustomerArchiveFilter = '' | 'only' | 'all'

export interface CustomerListParams {
  status?: CustomerStatus
  archived?: CustomerArchiveFilter
  page?: number
  limit?: number
  search?: string
}

export interface CustomerListResult {
  items: Customer[]
  page: number
  limit: number
  total: number
}

export interface CustomerPayload {
  name: string
  email?: string | null
  contact?: string | null
}

export async function listCustomers(
  token: string,
  params: CustomerListParams = {},
): Promise<CustomerListResult> {
  const { data, meta } = await request<Customer[] | null>('/api/v1/customers', {
    token,
    query: { page: params.page, limit: params.limit, search: params.search, status: params.status, archived: params.archived || undefined },
  })
  const items = data ?? []

  return {
    items,
    page: meta?.page ?? params.page ?? 1,
    limit: meta?.limit ?? params.limit ?? 10,
    total: meta?.total ?? items.length,
  }
}

export async function createCustomer(token: string, payload: CustomerPayload) {
  const { data } = await request<Customer>('/api/v1/customers', {
    method: 'POST',
    token,
    body: payload,
  })
  return data
}

export async function updateCustomer(
  token: string,
  id: string,
  payload: Partial<CustomerPayload>,
) {
  const { data } = await request<Customer>(`/api/v1/customers/${id}`, {
    method: 'PUT',
    token,
    body: payload,
  })
  return data
}

/** Deletes a customer without history. A customer with subscriptions is refused (409): archive it instead. */
export async function deleteCustomer(token: string, id: string) {
  await request<null>(`/api/v1/customers/${id}`, { method: 'DELETE', token })
}

/** Archives a customer whose subscriptions are all cancelled; history stays intact. */
export async function archiveCustomer(token: string, id: string) {
  const { data } = await request<Customer>(`/api/v1/customers/${id}/archive`, { method: 'POST', token })
  return data
}

export async function restoreCustomer(token: string, id: string) {
  const { data } = await request<Customer>(`/api/v1/customers/${id}/restore`, { method: 'POST', token })
  return data
}

export interface JSONMap {
  [key: string]: unknown
}

export interface ListParams {
  page?: number
  limit?: number
  search?: string
}

export interface ListResult<T> {
  items: T[]
  page: number
  limit: number
  total: number
}

export interface Service {
  id: string
  business_id: string
  name: string
  description: string
  meta: JSONMap | null
  created_at: string
}

export interface ServicePayload {
  name: string
  description?: string
  meta?: JSONMap | null
}

export async function listServices(token: string, params: ListParams = {}): Promise<ListResult<Service>> {
  const { data, meta } = await request<Service[] | null>('/api/v1/services', {
    token,
    query: { page: params.page, limit: params.limit, search: params.search },
  })
  const items = data ?? []
  return { items, page: meta?.page ?? params.page ?? 1, limit: meta?.limit ?? params.limit ?? 10, total: meta?.total ?? items.length }
}

export async function createService(token: string, payload: ServicePayload) {
  const { data } = await request<Service>('/api/v1/services', { method: 'POST', token, body: payload })
  return data
}

export async function updateService(token: string, id: string, payload: Partial<ServicePayload>) {
  const { data } = await request<Service>(`/api/v1/services/${id}`, { method: 'PUT', token, body: payload })
  return data
}

export async function deleteService(token: string, id: string) {
  await request<null>(`/api/v1/services/${id}`, { method: 'DELETE', token })
}

export interface Product {
  id: string
  service_id: string
  name: string
  description: string
  status: string
  meta: JSONMap | null
  /** Set when archived: hidden from new sales, kept on existing subscriptions. */
  archived_at: string | null
  /** Subscriptions (not cancelled) on any plan of this product. */
  subscription_count: number
  created_at: string
}

export interface ProductPayload {
  service_id: string
  name: string
  description?: string
  status?: string
  meta?: JSONMap | null
}

export async function listProducts(token: string, params: ListParams = {}): Promise<ListResult<Product>> {
  const { data, meta } = await request<Product[] | null>('/api/v1/products', {
    token,
    query: { page: params.page, limit: params.limit, search: params.search },
  })
  const items = data ?? []
  return { items, page: meta?.page ?? params.page ?? 1, limit: meta?.limit ?? params.limit ?? 10, total: meta?.total ?? items.length }
}

export async function createProduct(token: string, payload: ProductPayload) {
  const { data } = await request<Product>('/api/v1/products', { method: 'POST', token, body: payload })
  return data
}

export async function updateProduct(token: string, id: string, payload: Partial<ProductPayload>) {
  const { data } = await request<Product>(`/api/v1/products/${id}`, { method: 'PUT', token, body: payload })
  return data
}

export async function deleteProduct(token: string, id: string) {
  await request<null>(`/api/v1/products/${id}`, { method: 'DELETE', token })
}

export interface Plan {
  id: string
  public_id: string
  product_id: string
  name: string
  price: number
  billing_cycle: string
  trial_days: number
  meta: JSONMap | null
  archived_at: string | null
  /** Subscriptions (not cancelled) on this plan. */
  subscription_count: number
  /** A plan created by sales is pending until an admin approves it; rejected ones cannot be used. */
  approval_status?: ApprovalStatus
  /** A price change by sales waits for an admin's approval. */
  pending_pricing?: boolean
  created_at: string
}

export interface PlanPayload {
  product_id: string
  name: string
  price: number
  billing_cycle: string
  trial_days?: number
  meta?: JSONMap | null
}

export async function listPlans(token: string, params: ListParams = {}): Promise<ListResult<Plan>> {
  const { data, meta } = await request<Plan[] | null>('/api/v1/plans', {
    token,
    query: { page: params.page, limit: params.limit, search: params.search },
  })
  const items = data ?? []
  return { items, page: meta?.page ?? params.page ?? 1, limit: meta?.limit ?? params.limit ?? 10, total: meta?.total ?? items.length }
}

export async function createPlan(token: string, payload: PlanPayload) {
  const { data } = await request<Plan>('/api/v1/plans', { method: 'POST', token, body: payload })
  return data
}

export async function updatePlan(token: string, id: string, payload: Partial<PlanPayload>) {
  const { data } = await request<Plan>(`/api/v1/plans/${id}`, { method: 'PUT', token, body: payload })
  return data
}

export async function deletePlan(token: string, id: string) {
  await request<null>(`/api/v1/plans/${id}`, { method: 'DELETE', token })
}

/** How an add-on is offered on a product: always included, suggested first, or a normal choice. */
export type AddOnAttachmentKind = 'mandatory' | 'recommended' | 'optional'

export interface AddOnAttachment {
  product_id: string
  attachment: AddOnAttachmentKind
}

/** An add-on belongs to a service and is attached to any of its products. */
export interface AddOn {
  visible_in_checkout: boolean
  id: string
  service_id: string
  name: string
  price: number
  billing_cycle: string
  meta: JSONMap | null
  archived_at: string | null
  /** Subscriptions (not cancelled) carrying this add-on. */
  subscription_count: number
  /** An add-on created by sales is pending until an admin approves it; rejected ones cannot be used. */
  approval_status?: ApprovalStatus
  /** A price change by sales waits for an admin's approval. */
  pending_pricing?: boolean
  attachments: AddOnAttachment[]
  created_at: string
}

export interface AddOnPayload {
  visible_in_checkout?: boolean
  /** The owning service. Not needed when product_id is given. */
  service_id?: string
  /** Attach the new add-on to this product right away, as `attachment` (default optional). */
  product_id?: string
  attachment?: AddOnAttachmentKind
  name: string
  price: number
  billing_cycle: string
  meta?: JSONMap | null
}

export async function listAddOns(token: string, params: ListParams = {}): Promise<ListResult<AddOn>> {
  const { data, meta } = await request<AddOn[] | null>('/api/v1/add-ons', {
    token,
    query: { page: params.page, limit: params.limit, search: params.search },
  })
  const items = data ?? []
  return { items, page: meta?.page ?? params.page ?? 1, limit: meta?.limit ?? params.limit ?? 10, total: meta?.total ?? items.length }
}

export async function createAddOn(token: string, payload: AddOnPayload) {
  const { data } = await request<AddOn>('/api/v1/add-ons', { method: 'POST', token, body: payload })
  return data
}

export async function updateAddOn(token: string, id: string, payload: Partial<AddOnPayload>) {
  const { data } = await request<AddOn>(`/api/v1/add-ons/${id}`, { method: 'PUT', token, body: payload })
  return data
}

export async function deleteAddOn(token: string, id: string) {
  await request<null>(`/api/v1/add-ons/${id}`, { method: 'DELETE', token })
}

/** Archive (or restore) a product, plan or add-on. Archived items stay on existing subscriptions. */
export async function setCatalogArchived(token: string, kind: 'products' | 'plans' | 'add-ons', id: string, archived: boolean) {
  await request<unknown>(`/api/v1/${kind}/${id}/${archived ? 'archive' : 'restore'}`, { method: 'POST', token })
}

/** Attach an add-on to a product, or change how it is attached. */
export async function attachAddOn(token: string, productId: string, addOnId: string, attachment: AddOnAttachmentKind) {
  const { data } = await request<AddOn>(`/api/v1/products/${productId}/add-ons/${addOnId}`, { method: 'PUT', token, body: { attachment } })
  return data
}

export async function detachAddOn(token: string, productId: string, addOnId: string) {
  const { data } = await request<AddOn>(`/api/v1/products/${productId}/add-ons/${addOnId}`, { method: 'DELETE', token })
  return data
}

/** Reads every page of a list endpoint (the API returns at most 100 per page). */
export async function listAll<T>(
  token: string,
  list: (token: string, params: ListParams) => Promise<ListResult<T>>,
): Promise<T[]> {
  const items: T[] = []
  for (let page = 1; page <= 50; page++) {
    const result = await list(token, { page, limit: 100 })
    items.push(...result.items)
    if (result.items.length === 0 || items.length >= result.total) break
  }
  return items
}

export interface DashboardSummary {
  range_stats?: DashboardRangeStats
  active_customers: number
  active_subscriptions: number
  mrr: number
  due_invoices: number
  revenue_this_month: number
  outstanding_amount: number
  overdue_amount: number
  payments_succeeded: number
  payments_failed: number
  autopay_succeeded: number
  autopay_failed: number
  new_subscriptions: number
  cancelled_subscriptions: number
  revenue_by_plan: Array<{ plan_id: string; name: string; amount: number }>
  monthly_performance: Array<{ month: string; value: number }>
  yearly_breakdown: Array<{ year: string; income: number }>
}

export interface DashboardRangePoint {
  date: string; revenue: number; new_subscriptions: number; cancelled_subscriptions: number
  payments_succeeded: number; payments_failed: number; autopay_succeeded: number; autopay_failed: number
}
export interface DashboardRangeStats {
  from: string; to: string; timezone: string; granularity: 'day' | 'week' | 'month'
  series: DashboardRangePoint[]; revenue_by_plan: DashboardSummary['revenue_by_plan']
  /** The period of the same length right before this one. */
  comparison?: DashboardRangeComparison
}
export type DashboardTotalKey = Exclude<keyof DashboardRangePoint, 'date'> | 'plan_revenue'
export type DashboardRangeTotals = Record<DashboardTotalKey, number>
export interface DashboardRangeComparison {
  previous_from: string; previous_to: string
  current: DashboardRangeTotals; previous: DashboardRangeTotals
  /** Percent change, one decimal. Null when the previous value is 0 (or hidden for Sales). */
  change: Record<DashboardTotalKey, number | null>
  previous_series: DashboardRangePoint[]
}
export async function getDashboardSummary(token: string, period?: { from: string; to: string; granularity: 'day' | 'week' | 'month' }) {
  const { data } = await request<DashboardSummary>('/api/v1/dashboard/summary', { token, query: period })
  return data
}

export interface PlatformDashboardSummary {
  active_businesses: number
  past_due_businesses: number
  revenue_this_month: number
  outstanding_amount: number
  failed_autopay_this_month: number
}

export async function getPlatformDashboardSummary(token: string) {
  const { data } = await request<PlatformDashboardSummary>('/api/v1/platform/dashboard/summary', { token })
  return data
}

export type InvoiceStatus = 'pending' | 'paid' | 'failed' | 'cancelled'

export interface Invoice {
  checkout_status?: string
  id: string
  subscription_id: string
  invoice_number: string
  amount: number
  status: InvoiceStatus
  due_date: string | null
  paid_at: string | null
  created_at: string
  customer_id: string
  customer_name: string
  customer_email: string | null
  plan_name: string
}

export interface InvoiceItem {
  id: string
  invoice_id: string
  item_type: string
  description: string
  quantity: number
  unit_price: number
  subtotal: number
  meta: JSONMap
  created_at: string
}

export interface InvoicePayment {
  id: string
  invoice_id: string
  provider: string
  provider_transaction_id: string | null
  amount: number
  status: string
  paid_at: string | null
  created_at: string
}

export interface InvoiceDetail extends Invoice {
  items: InvoiceItem[]
  payment?: InvoicePayment
}

export interface InvoiceListParams extends ListParams {
  status?: InvoiceStatus
}

export async function listInvoices(
  token: string,
  params: InvoiceListParams = {},
): Promise<ListResult<Invoice>> {
  const { data, meta } = await request<Invoice[] | null>('/api/v1/invoices', {
    token,
    query: { page: params.page, limit: params.limit, search: params.search, status: params.status },
  })
  const items = data ?? []
  return {
    items,
    page: meta?.page ?? params.page ?? 1,
    limit: meta?.limit ?? params.limit ?? 10,
    total: meta?.total ?? items.length,
  }
}

export async function getInvoice(token: string, id: string, signal?: AbortSignal) {
  const { data } = await request<InvoiceDetail>(`/api/v1/invoices/${id}`, { token, signal })
  return data
}

export async function markInvoicePaid(token: string, id: string) {
  const { data } = await request<InvoiceDetail>(`/api/v1/invoices/${id}/mark-paid`, {
    method: 'POST',
    token,
  })
  return data
}

export interface CheckoutLink {
  token: string
  checkout_url: string
  expires_at: string
}

export interface PublicCheckout {
	card_registration?: boolean
	payment_provider?: 'xendit' | 'midtrans'
	billing_cycle?: 'monthly' | 'yearly'
	trial_days?: number
	trial_ends_at?: string
  items?: { type: string; description: string; quantity: number; subtotal: number }[]
  invoice_number: string
  amount: number
  invoice_status: InvoiceStatus | 'not_issued'
  checkout_status: 'created' | 'creating' | 'active' | 'completed' | 'expired' | 'failed' | 'cancelled'
  /** Latest Midtrans trial card verification attempt. */
  trial_card_authorization?: 'pending' | 'verifying' | 'failed'
  customer_name: string
  customer_email?: string
  customer_mobile?: string
  business_name: string
  plan_name: string
  expires_at: string
}

export interface StartCheckoutPayload {
	card_consent?: boolean
  name: string
  email: string
  mobile: string
  parent_origin?: string
}

export interface StartedCheckout {
	card_registration?: boolean
  /** Rupiah held (and cancelled at once) to verify a Midtrans trial card. */
  verification_amount?: number
  provider: 'xendit' | 'midtrans'
  payment_session_id: string
  mode: 'COMPONENTS' | 'SNAP' | 'CORE'
  client_key?: string
  environment?: 'sandbox' | 'production'
  authentication_url?: string
  components_sdk_key?: string
  snap_token?: string
  snap_client_key?: string
  snap_script_url?: string
  status: 'active'
  expires_at: string
}

export async function createCheckoutLink(token: string, invoiceID: string) {
  const { data } = await request<CheckoutLink>(`/api/v1/invoices/${invoiceID}/checkout-links`, {
    method: 'POST',
    token,
  })
  return data
}

export async function getPublicCheckout(token: string) {
  const { data } = await request<PublicCheckout>(`/api/v1/checkout/${token}`)
  return data
}

export async function cancelPublicCheckout(token: string) {
  const { data } = await request<PublicCheckout>(`/api/v1/checkout/${token}/cancel`, { method: 'POST' })
  return data
}

// Trial card verification: the backend holds a small amount on the card and
// cancels it. Only the single-use card token from getCardToken is sent.
export async function authorizeMidtransTrialCard(token: string, cardToken: string) {
  const { data } = await request<{ authentication_url?: string; status: 'pending' | 'verifying' | 'completed' | 'register_required' }>(`/api/v1/checkout/${token}/card-authorization`, {
    method: 'POST', body: { token_id: cardToken },
  })
  return data
}

export type MidtransTrialRegistration = { saved_token_id: string; transaction_id: string }

// Fallback when the merchant's Midtrans account cannot hold an amount on the
// card: the receipt from MidtransNew3ds.registerCard (no charge). The backend
// accepts it only after Midtrans refused the authorization for this checkout.
export async function registerMidtransTrialCard(token: string, receipt: MidtransTrialRegistration) {
  const { data } = await request<PublicCheckout>(`/api/v1/checkout/${token}/card-registration`, {
    method: 'POST', body: receipt,
  })
  return data
}

export async function verifyMidtransTrialCard(token: string) {
  const { data } = await request<PublicCheckout>(`/api/v1/checkout/${token}/card-authorization/verify`, { method: 'POST' })
  return data
}

export async function verifyMidtransCard(token: string) {
  const { data } = await request<PublicCheckout>(`/api/v1/checkout/${token}/card-payment/verify`, { method: 'POST' })
  return data
}

export async function startPublicCheckout(token: string, payload: StartCheckoutPayload) {
  const { data } = await request<StartedCheckout>(`/api/v1/checkout/${token}/session`, {
    method: 'POST',
    body: payload,
  })
  return data
}

export async function chargeMidtransCard(token: string, payload: { token_id: string; name: string; email: string; mobile: string }) {
  const { data } = await request<{ authentication_url?: string; status: string }>(`/api/v1/checkout/${token}/card-payment`, {
    method: 'POST', body: payload,
  })
  return data
}

export interface Coupon {
  id: string
  business_id: string
  code: string
  discount_type: 'percentage' | 'fixed'
  discount_value: number
  max_usage: number | null
  used_count: number
  expires_at: string | null
  /** How many invoices of a subscription carry the discount. */
  duration: CouponDuration
  /** Number of discounted invoices; only for repeating. */
  duration_cycles: number | null
  created_at: string
  /** A coupon created by sales is pending, and unusable, until an admin approves it. */
  approval_status?: ApprovalStatus
  /** A discount change by sales waits for an admin's approval. */
  pending_pricing?: boolean
}

export interface CouponPayload {
  code: string
  discount_type: 'percentage' | 'fixed'
  discount_value: number
  max_usage?: number | null
  expires_at?: string | null
  duration?: CouponDuration
  duration_cycles?: number | null
}

export async function listCoupons(token: string, params: ListParams = {}): Promise<ListResult<Coupon>> {
  const { data, meta } = await request<Coupon[] | null>('/api/v1/coupons', {
    token,
    query: { page: params.page, limit: params.limit, search: params.search },
  })
  const items = data ?? []
  return {
    items,
    page: meta?.page ?? params.page ?? 1,
    limit: meta?.limit ?? params.limit ?? 10,
    total: meta?.total ?? items.length,
  }
}

export async function createCoupon(token: string, payload: CouponPayload) {
  const { data } = await request<Coupon>('/api/v1/coupons', {
    method: 'POST',
    token,
    body: payload,
  })
  return data
}

export async function updateCoupon(token: string, id: string, payload: Partial<CouponPayload>) {
  const { data } = await request<Coupon>(`/api/v1/coupons/${id}`, {
    method: 'PUT',
    token,
    body: payload,
  })
  return data
}

export async function deleteCoupon(token: string, id: string) {
  await request<null>(`/api/v1/coupons/${id}`, { method: 'DELETE', token })
}

export type ApprovalStatus = 'pending' | 'approved' | 'rejected'
/** subscription: a cancellation by sales (change kind cancel). */
export type PricingEntityType = 'coupon' | 'plan' | 'add_on' | 'subscription'

/** Money fields of a plan, add-on or coupon in a pricing request. */
export interface PricingValues {
  price?: number
  billing_cycle?: string
  trial_days?: number
  discount_type?: 'percentage' | 'fixed'
  discount_value?: number
  max_usage?: number | null
  expires_at?: string | null
  duration?: CouponDuration
  duration_cycles?: number | null
}

/** Before and after of a cancellation request: the status, and the reason sales gave. */
export interface CancelValues {
  status?: string
  reason?: string
}

/** A money change or a cancellation made by sales, applied only when an admin approves it. */
export interface PricingApproval {
  id: string
  entity_type: PricingEntityType
  entity_id: string | null
  change: {
    /**
     * create: a new coupon waiting to be usable; update: new values for an
     * existing item; cancel: a subscription cancelled by sales.
     */
    kind: 'create' | 'update' | 'cancel'
    label: string
    before?: PricingValues & CancelValues
    after: PricingValues & CancelValues
  }
  status: ApprovalStatus
  requested_by: string | null
  requested_by_name: string | null
  decided_by: string | null
  decided_by_name: string | null
  decided_at: string | null
  created_at: string
  /** The item's current name or coupon code; null once it was deleted. */
  entity_name: string | null
}

export async function listPricingApprovals(token: string, params: ListParams & { status?: ApprovalStatus | '' } = {}): Promise<ListResult<PricingApproval>> {
  const { data, meta } = await request<PricingApproval[] | null>('/api/v1/pricing-approvals', {
    token,
    query: { page: params.page, limit: params.limit, status: params.status },
  })
  const items = data ?? []
  return { items, page: meta?.page ?? params.page ?? 1, limit: meta?.limit ?? params.limit ?? 20, total: meta?.total ?? items.length }
}

/** Asks an admin to set new money values of an existing plan, add-on or coupon. */
export async function requestPricingChange(token: string, entityType: PricingEntityType, entityId: string, after: PricingValues) {
  const { data } = await request<PricingApproval>('/api/v1/pricing-approvals', {
    method: 'POST',
    token,
    body: { entity_type: entityType, entity_id: entityId, after },
  })
  return data
}

export async function approvePricingApproval(token: string, id: string) {
  const { data } = await request<PricingApproval>(`/api/v1/pricing-approvals/${id}/approve`, { method: 'POST', token })
  return data
}

export async function rejectPricingApproval(token: string, id: string) {
  const { data } = await request<PricingApproval>(`/api/v1/pricing-approvals/${id}/reject`, { method: 'POST', token })
  return data
}

export type SubscriptionStatus = 'pending' | 'trial' | 'active' | 'paused' | 'cancelled'

export interface Subscription {
  checkout_status?: string
  id: string
  customer_id: string
  plan_id: string
  status: SubscriptionStatus
  start_date: string
  next_billing_date: string | null
  end_date: string | null
  trial_ends_at: string | null
  meta: JSONMap | null
  created_at: string
  /** Included by the list endpoint. */
  customer_name?: string
  plan_name?: string
  plan_price?: number
  /** A cancellation by sales waits for an admin. */
  pending_cancellation?: boolean
}

export interface SubscriptionListParams extends ListParams {
  status?: SubscriptionStatus
}

export interface SubscriptionDetail extends Subscription {
  customer?: { id: string; name: string; email: string | null }
  plan?: {
    id: string
    name: string
    price: number
    billing_cycle: string
    trial_days: number
  }
  product?: { id: string; name: string }
  service?: { id: string; name: string }
  add_ons?: Array<{
    id: string
    add_on_id: string
    name: string
    price: number
    quantity: number
  }>
  coupons?: Array<{
    id: string
    coupon_id: string
    code: string
    discount_type: string
    discount_value: number
    duration: CouponDuration
    duration_cycles: number | null
    /** Discounted invoices still left on this subscription; null = forever. */
    remaining_cycles: number | null
  }>
}

export async function listSubscriptions(
  token: string,
  params: SubscriptionListParams = {},
): Promise<ListResult<Subscription>> {
  const { data, meta } = await request<Subscription[] | null>('/api/v1/subscriptions', {
    token,
    query: {
      page: params.page,
      limit: params.limit,
      search: params.search,
      status: params.status,
    },
  })
  const items = data ?? []
  return {
    items,
    page: meta?.page ?? params.page ?? 1,
    limit: meta?.limit ?? params.limit ?? 10,
    total: meta?.total ?? items.length,
  }
}

export async function getSubscription(token: string, id: string) {
  const { data } = await request<SubscriptionDetail>(`/api/v1/subscriptions/${id}`, { token })
  return data
}

export async function cancelSubscription(token: string, id: string, reason = '') {
  const { data } = await request<SubscriptionDetail>(`/api/v1/subscriptions/${id}/cancel`, {
    method: 'POST',
    token,
    body: { reason },
  })
  return data
}

export async function pauseSubscription(token: string, id: string, reason = '') {
  const { data } = await request<SubscriptionDetail>(`/api/v1/subscriptions/${id}/pause`, {
    method: 'POST',
    token,
    body: { reason },
  })
  return data
}

export async function resumeSubscription(token: string, id: string) {
  const { data } = await request<SubscriptionDetail>(`/api/v1/subscriptions/${id}/resume`, {
    method: 'POST',
    token,
  })
  return data
}

export interface SubscriptionItemInput {
  add_on_id: string
  quantity: number
}

export interface SubscriptionPreviewPayload {
  plan_id: string
  add_ons?: SubscriptionItemInput[]
  coupon_code?: string
}

export interface SubscriptionPreview {
  plan_amount: number
  add_on_amount: number
  discount_amount: number
  total_amount: number
  items: PreviewItem[]
}

/** A line of a price preview. A discount says how many invoices carry it. */
export interface PreviewItem {
  type: string; name: string; quantity: number; unit_price: number; subtotal: number
  discount_duration?: CouponDuration; discount_cycles?: number | null
}

export async function previewSubscription(token: string, payload: SubscriptionPreviewPayload, signal?: AbortSignal) {
  const { data } = await request<SubscriptionPreview>('/api/v1/subscriptions/preview', { method: 'POST', token, body: payload, signal })
  return data
}

export async function createSubscription(token: string, payload: SubscriptionPreviewPayload & { customer_id: string }) {
  const { data } = await request<SubscriptionDetail>('/api/v1/subscriptions', { method: 'POST', token, body: payload })
  return data
}

export async function addSubscriptionAddOn(token: string, id: string, item: SubscriptionItemInput) {
  const { data } = await request<SubscriptionDetail>(`/api/v1/subscriptions/${id}/add-ons`, { method: 'POST', token, body: item })
  return data
}

export async function removeSubscriptionAddOn(token: string, id: string, addOnID: string) {
  const { data } = await request<SubscriptionDetail>(`/api/v1/subscriptions/${id}/add-ons/${addOnID}`, { method: 'DELETE', token })
  return data
}

export async function applySubscriptionCoupon(token: string, id: string, couponCode: string) {
  const { data } = await request<SubscriptionDetail>(`/api/v1/subscriptions/${id}/coupons`, { method: 'POST', token, body: { coupon_code: couponCode } })
  return data
}

export async function removeSubscriptionCoupon(token: string, id: string, couponID: string) {
  const { data } = await request<SubscriptionDetail>(`/api/v1/subscriptions/${id}/coupons/${couponID}`, { method: 'DELETE', token })
  return data
}

export interface PaymentHistoryItem {
  id: string
  invoice_id: string
  invoice_number: string
  subscription_id: string
  customer_id: string
  customer_name: string
  payment_id: string | null
  checkout_id: string | null
  autopay_charge_id: string | null
  provider: string
  amount: number
  status: string
  session_status: string | null
  failure_code: string | null
  review_required: boolean
  attempted_at: string
  paid_at: string | null
}

export async function listPayments(
  token: string,
  params: { page?: number; limit?: number; status?: string; subscription_id?: string; invoice_id?: string } = {},
  signal?: AbortSignal,
): Promise<ListResult<PaymentHistoryItem>> {
  const { data, meta } = await request<PaymentHistoryItem[] | null>('/api/v1/payments', { token, signal, query: params })
  const items = data ?? []
  return { items, page: meta?.page ?? params.page ?? 1, limit: meta?.limit ?? params.limit ?? 10, total: meta?.total ?? items.length }
}

export interface AuditActor {
  id: string
  name: string
  role: UserRole
  active: boolean
}

export interface AuditLogEntry {
  id: string
  action: string
  entity_type: string
  entity_id: string | null
  old_value: Record<string, unknown> | null
  new_value: Record<string, unknown> | null
  created_at: string
  /** Null for actions done by the system or by a member who was removed. */
  actor: AuditActor | null
}

/** Team activity log (admin only). `action` is a comma-separated list; dates are YYYY-MM-DD. */
export async function listAuditLogs(
  token: string,
  params: { page?: number; limit?: number; user_id?: string; action?: string; from?: string; to?: string } = {},
  signal?: AbortSignal,
): Promise<ListResult<AuditLogEntry>> {
  const { data, meta } = await request<AuditLogEntry[] | null>('/api/v1/audit-logs', { token, signal, query: params })
  const items = data ?? []
  return { items, page: meta?.page ?? params.page ?? 1, limit: meta?.limit ?? params.limit ?? 20, total: meta?.total ?? items.length }
}

export interface PaymentMethodSummary {
  id: string
  provider: string
  is_default: boolean
  created_at: string
}

export async function listPaymentMethods(token: string, customerID: string) {
  const { data } = await request<PaymentMethodSummary[] | null>(`/api/v1/customers/${customerID}/payment-methods`, { token })
  return data ?? []
}

export interface AutopaySettings {
  subscription_id: string
  payment_method_id: string
  enabled: boolean
  consent_reference: string
  consented_at: string
  consent_expires_at: string
  max_amount: number
  effective_at: string
  updated_at: string
}

export interface AutopayPayload {
  enabled: boolean
  payment_method_id?: string
  consent_reference?: string
  consented_at?: string
  consent_expires_at?: string
  max_amount?: number
}

export async function getAutopay(token: string, subscriptionID: string) {
  const { data } = await request<AutopaySettings>(`/api/v1/subscriptions/${subscriptionID}/autopay`, { token })
  return data
}

export async function setAutopay(token: string, subscriptionID: string, payload: AutopayPayload) {
  const { data } = await request<AutopaySettings>(`/api/v1/subscriptions/${subscriptionID}/autopay`, { method: 'PUT', token, body: payload })
  return data
}

export interface PlatformPlan {
  code: string
  name: string
  amount: number
  currency: string
  billing_cycle: string
  trial_days?: number
  /** Amount a new auto-debit consent covers (the scheduled price when higher). */
  auto_renew_consent_amount?: number
  /** Auto-debit agreement shown next to the consent checkbox. */
  auto_renew_consent_text: string
  pending_price?: number | null
  pending_price_effective_at?: string | null
}

export interface PlatformInvoice {
  id: string
  amount: number
  status: 'pending' | 'paid' | 'void'
  period_start: string
  period_end: string
  due_date: string
  paid_at: string | null
  created_at: string
}

export interface PlatformSubscription {
  business_id: string
  status: PlatformSubscriptionStatus
  paid_through: string | null
  next_billing_date: string | null
  auto_renew: boolean
  consent_at: string | null
  pending_invoice?: PlatformInvoice
  checkout_available: boolean
  legacy_checkout_active: boolean
  /** Cancelled, the paid period still runs and a card is saved. */
  can_resume_renewal: boolean
  trial_ends_at?: string | null
  grace_ends_at?: string | null
  inactive_at?: string | null
  consented_amount?: number | null
  /** Auto-debit is on but the admin has not agreed to the current or scheduled price. */
  needs_reconsent?: boolean
  plan?: PlatformPlan
}

export interface PlatformCheckout {
  invoice_id: string
  amount: number
  payment_session_id: string
  mode: 'COMPONENTS'
  components_sdk_key: string
  status: string
  /** True when this checkout can be finished with simulatePlatformPayment (mock Xendit, never production). */
  simulated?: boolean
}

export async function getPlatformPlan(token: string) {
  return (await request<PlatformPlan>('/api/v1/platform/plan', { token })).data
}

export type PlatformAccessState = Pick<PlatformSubscription, 'status' | 'trial_ends_at' | 'grace_ends_at'>

/** Trial, grace or inactive state for every member; carries no price. */
export async function getPlatformAccess(token: string) {
  return (await request<PlatformAccessState>('/api/v1/platform-access', { token })).data
}

export async function getPlatformSubscription(token: string) {
  return (await request<PlatformSubscription>('/api/v1/platform/subscription', { token })).data
}

export async function getPlatformInvoices(token: string) {
  return (await request<PlatformInvoice[]>('/api/v1/platform/invoices', { token })).data
}

/** PayLanggan as the biller: a name and invoice settings shaped like a business. */
export interface PlatformSeller {
  name: string
  meta: JSONMap
}

/** One platform invoice with what its printed copy shows. */
export interface PlatformInvoiceDocument {
  seller: PlatformSeller
  invoice: PlatformInvoice & {
    plan_name: string
    business_name: string
    business_email: string
    business_address: string
    business_tax_id: string
  }
}

export async function getPlatformInvoiceDocument(token: string, id: string) {
  return (await request<PlatformInvoiceDocument>(`/api/v1/platform/invoices/${encodeURIComponent(id)}/document`, { token })).data
}

export async function startPlatformCheckout(token: string) {
  return (await request<PlatformCheckout>(
    '/api/v1/platform/subscription/checkout',
    { method: 'POST', token, body: { auto_renew_consent: true } },
  )).data
}

export async function resumePlatformCheckout(token: string) {
  return (await request<PlatformCheckout>('/api/v1/platform/subscription/checkout', { token })).data
}

/** Finishes the active checkout without a card; only available with mock Xendit outside production. */
export async function simulatePlatformPayment(token: string) {
  await request<null>('/api/v1/platform/subscription/checkout/simulate', { method: 'POST', token })
}

/** Turns auto-renewal back on after cancelling, with fresh consent. */
export async function resumePlatformRenewal(token: string) {
  return (await request<PlatformSubscription>(
    '/api/v1/platform/subscription/resume-renewal',
    { method: 'POST', token, body: { auto_renew_consent: true } },
  )).data
}

/** Agrees to the plan's new price, so auto-debit keeps paying the invoices. */
export async function reconsentPlatformPrice(token: string) {
  return (await request<PlatformSubscription>(
    '/api/v1/platform/subscription/reconsent',
    { method: 'POST', token, body: { auto_renew_consent: true } },
  )).data
}

/** A PayLanggan plan as the landing page shows it (no sign-in needed). */
export interface PublicPlatformPlan {
  code: string
  name: string
  monthly_price: number
  trial_days: number
  landing_features: string[]
  pending_price: number | null
  pending_price_effective_at: string | null
}

export async function getPublicPlatformPlans() {
  return (await request<PublicPlatformPlan[]>('/api/v1/public/platform-plans')).data
}

export async function cancelPlatformSubscription(token: string) {
  return request<null>('/api/v1/platform/subscription/cancel', { method: 'POST', token })
}

export async function getBusinessPaymentGateway(token: string) {
  return (await request<BusinessPaymentGatewayDTO | null>('/api/v1/settings/payment-gateway', { token })).data
}

export async function saveBusinessPaymentGateway(token: string, payload: BusinessPaymentGatewayInput) {
  return (await request<BusinessPaymentGatewayDTO>('/api/v1/settings/payment-gateway', {
    method: 'PUT', token, body: payload,
  })).data
}

export async function deleteBusinessPaymentGateway(token: string) {
  await request<{ removed: boolean }>('/api/v1/settings/payment-gateway', { method: 'DELETE', token })
}

export interface CheckoutAddOnSelection { add_on_id: string; quantity: number }
export interface EmbedPlanPreview {
  business_name: string; plan_name: string; billing_cycle: string; amount: number
  due_now: number; trial_days: number; coupon_code?: string
  /** Mandatory add-ons are always charged; the checkout shows them as included. */
  add_ons: Array<{ id: string; name: string; price: number; attachment?: AddOnAttachmentKind }>
  items: Array<Omit<PreviewItem, 'unit_price'>>
}
export interface EmbedCheckoutOrder {
  checkout_url?: string; external_order_id: string; invoice_id: string; invoice_status: string
  subscription_id: string; subscription_status: string; trial_ends_at?: string
}
export async function getEmbedPlan(site: string, plan: string, addOns: CheckoutAddOnSelection[] = [], couponCode = '', signal?: AbortSignal) {
  const query = new URLSearchParams({ add_ons: JSON.stringify(addOns), coupon_code: couponCode })
  return (await request<EmbedPlanPreview>(`/api/v1/embed/sites/${encodeURIComponent(site)}/plans/${encodeURIComponent(plan)}?${query}`, { signal })).data
}
export async function createEmbedCheckout(site: string, plan: string, customer: { name: string; email: string; mobile: string }, options: { add_ons?: CheckoutAddOnSelection[]; coupon_code?: string; request_id?: string } = {}) {
  return (await request<EmbedCheckoutOrder>(`/api/v1/embed/sites/${encodeURIComponent(site)}/orders`, {
    method: 'POST', body: { ...(plan.startsWith('pl_plan_') ? { plan_public_id: plan } : { plan_id: plan }), customer, ...options },
  })).data
}


export type EmailDeliveryStatus = 'queued' | 'sending' | 'sent' | 'previewed' | 'failed' | 'cancelled'
export interface InvoiceEmailState {
  mode: 'disabled' | 'preview' | 'smtp'
  delivery: { status: EmailDeliveryStatus; recipient: string; attempts: number; last_error: string | null; sent_at: string | null } | null
}
export async function getInvoiceEmail(token: string, id: string, signal?: AbortSignal) {
  return (await request<InvoiceEmailState>(`/api/v1/invoices/${id}/email`, { token, signal })).data
}
export async function queueInvoiceEmail(token: string, id: string, signal?: AbortSignal) {
  return (await request<InvoiceEmailState>(`/api/v1/invoices/${id}/email`, { token, method: 'POST', signal })).data
}
export async function previewInvoiceEmail(token: string, id: string) {
  return (await request<{subject: string; html: string; logo_warning?: string}>(`/api/v1/invoices/${id}/email-preview`, { token })).data
}

export interface InvoiceAppearancePreview { subject: string; html: string; logo_warning: string }
export async function previewInvoiceAppearance(token: string, settings: JSONMap, kind: EmailCopyKind, signal?: AbortSignal) {
  return (await request<InvoiceAppearancePreview>('/api/v1/invoice-appearance/preview', { token, method: 'POST', body: { settings, kind }, signal })).data
}

// ---------------------------------------------------------------------------
// Super Admin console (/api/v1/admin). Business data here is read-only.

export type PlatformSubscriptionStatus = 'not_subscribed' | 'pending' | 'trialing' | 'active' | 'past_due' | 'inactive' | 'cancelled'
export type BusinessStatus = 'active' | 'suspended'

export interface AdminMonthPoint { month: string; revenue: number; new_businesses: number }
export type AdminAttentionKind = 'past_due' | 'charge_review' | 'checkout_failed' | 'invoice_stuck'
export interface AdminAttentionItem {
  kind: AdminAttentionKind; business_id: string; business_name: string; entity_id: string; detail: string; at: string
}
export interface AdminOverview {
  businesses: number; new_businesses_this_month: number; suspended_businesses: number
  active_subscriptions: number; past_due_subscriptions: number; cancelled_subscriptions: number
  trialing_subscriptions?: number; inactive_subscriptions?: number
  mrr: number; revenue_this_month: number; outstanding_amount: number; failed_autopay_this_month: number
  series: AdminMonthPoint[]; attention: AdminAttentionItem[]; generated_at: string
}

export interface PlatformTrendPoint { date: string; revenue: number; new_businesses: number }
export type PlatformTrendKey = Exclude<keyof PlatformTrendPoint, 'date'>
export interface PlatformTrendComparison {
  previous_from: string; previous_to: string
  current: Record<PlatformTrendKey, number>
  previous: Record<PlatformTrendKey, number>
  change: Record<PlatformTrendKey, number | null>
  previous_series: PlatformTrendPoint[]
}
export interface PlatformTrendStats {
  from: string; to: string; timezone: string; granularity: string
  series: PlatformTrendPoint[]
  comparison?: PlatformTrendComparison
}

export interface AdminBusiness {
  id: string; name: string; status: BusinessStatus; created_at: string; suspended_at: string | null
  owner_name: string | null; owner_email: string | null
  platform_status: PlatformSubscriptionStatus; paid_through: string | null
  customers: number; active_subscriptions: number; revenue_this_month: number
}
export interface AdminBusinessDetail extends AdminBusiness {
  suspended_reason: string | null; timezone: string; users: number; outstanding_amount: number
  gateway_provider: string | null; gateway_environment: string | null; gateway_verified_at: string | null
  embed_sites: number; next_billing_date: string | null; auto_renew: boolean; auto_debit: boolean
}
export interface AdminTeamMember {
  id: string; name: string; email: string; role: UserRole; created_at: string; deactivated_at: string | null
}
export interface AdminPayment {
  id: string; invoice_id: string; invoice_number: string; customer_name: string; provider: string
  amount: number; status: string; paid_at: string | null; created_at: string
}
export interface AdminPlatformInvoice {
  id: string; business_id: string; business_name: string; period_start: string; period_end: string
  amount: number; status: 'pending' | 'paid'; overdue: boolean; due_date: string; paid_at: string | null
  created_at: string; charge_status: string | null; checkout_pending: boolean
}
export interface AdminCharge {
  id: string; invoice_id: string; business_id: string; business_name: string; kind: 'autopay' | 'checkout'
  reference_id: string; status: string; failure_code: string | null; failure_label: string | null; amount: number; period_start: string
  created_at: string; updated_at: string
}
export interface AdminBusinessCount { business_id: string; business_name: string; count: number; last_at: string | null }
export interface AdminHealth {
  webhook_failures: AdminBusinessCount[]; email_failures: AdminBusinessCount[]; without_gateway: AdminBusinessCount[]
  stuck_invoices: AdminPlatformInvoice[]; review_charges: number; stuck_checkouts: number
  webhook_failures_7d: number; email_failures_7d: number
}
export interface AdminActivityEntry {
  id: string; action: string; entity_type: string; entity_id: string | null
  old_value: Record<string, unknown> | null; new_value: Record<string, unknown> | null; created_at: string
  actor_id: string | null; actor_name: string | null; actor_email: string | null
  business_id: string | null; business_name: string | null
}

type AdminQuery = Record<string, string | number | undefined>

async function adminList<T>(token: string, path: string, query: AdminQuery = {}, signal?: AbortSignal): Promise<ListResult<T>> {
  const { data, meta } = await request<T[] | null>(`/api/v1/admin${path}`, { token, signal, query })
  const items = data ?? []
  return { items, page: meta?.page ?? Number(query.page ?? 1), limit: meta?.limit ?? 20, total: meta?.total ?? items.length }
}

export async function getAdminOverview(token: string, signal?: AbortSignal) {
  return (await request<AdminOverview>('/api/v1/admin/overview', { token, signal })).data
}
export async function getPlatformTrends(token: string, params: { from: string; to: string; granularity: string }, signal?: AbortSignal) {
  return (await request<PlatformTrendStats>('/api/v1/admin/overview/trends', { token, query: params, signal })).data
}
export function listAdminBusinesses(token: string, query: { page?: number; search?: string; status?: string; platform_status?: string }, signal?: AbortSignal) {
  return adminList<AdminBusiness>(token, '/businesses', query, signal)
}
export async function getAdminBusiness(token: string, id: string, signal?: AbortSignal) {
  return (await request<{ business: AdminBusinessDetail; summary: DashboardSummary }>(`/api/v1/admin/businesses/${encodeURIComponent(id)}`, { token, signal })).data
}
export async function listAdminBusinessUsers(token: string, id: string, signal?: AbortSignal) {
  return (await request<AdminTeamMember[] | null>(`/api/v1/admin/businesses/${encodeURIComponent(id)}/users`, { token, signal })).data ?? []
}
export function listAdminBusinessCustomers(token: string, id: string, query: { page?: number; search?: string }, signal?: AbortSignal) {
  return adminList<Customer>(token, `/businesses/${encodeURIComponent(id)}/customers`, query, signal)
}
export function listAdminBusinessSubscriptions(token: string, id: string, query: { page?: number; search?: string; status?: string }, signal?: AbortSignal) {
  return adminList<Subscription>(token, `/businesses/${encodeURIComponent(id)}/subscriptions`, query, signal)
}
export function listAdminBusinessInvoices(token: string, id: string, query: { page?: number; search?: string; status?: string }, signal?: AbortSignal) {
  return adminList<Invoice>(token, `/businesses/${encodeURIComponent(id)}/invoices`, query, signal)
}
export function listAdminBusinessPayments(token: string, id: string, query: { page?: number }, signal?: AbortSignal) {
  return adminList<AdminPayment>(token, `/businesses/${encodeURIComponent(id)}/payments`, query, signal)
}
export function listAdminBusinessPlatformInvoices(token: string, id: string, query: { page?: number }, signal?: AbortSignal) {
  return adminList<AdminPlatformInvoice>(token, `/businesses/${encodeURIComponent(id)}/platform-invoices`, query, signal)
}
export function listAdminBusinessActivity(token: string, id: string, query: { page?: number }, signal?: AbortSignal) {
  return adminList<AuditLogEntry>(token, `/businesses/${encodeURIComponent(id)}/activity`, query, signal)
}
export async function suspendBusiness(token: string, id: string, reason: string) {
  return (await request<AdminBusinessDetail>(`/api/v1/admin/businesses/${encodeURIComponent(id)}/suspend`, { token, method: 'POST', body: { reason } })).data
}
export async function reactivateBusiness(token: string, id: string) {
  return (await request<AdminBusinessDetail>(`/api/v1/admin/businesses/${encodeURIComponent(id)}/reactivate`, { token, method: 'POST' })).data
}
export async function extendPlatformSubscription(token: string, id: string, months: number, note: string) {
  return (await request<AdminBusinessDetail>(`/api/v1/admin/businesses/${encodeURIComponent(id)}/platform-subscription/extend`, { token, method: 'POST', body: { months, note } })).data
}
/** A PayLanggan plan in the Super Admin console, with its businesses per status. */
export interface AdminPlatformPlan {
  id: string; code: string; name: string; monthly_price: number; trial_days: number
  landing_features: string[]; is_default: boolean; active: boolean; sort_order: number
  pending_price: number | null; pending_price_effective_at: string | null
  created_at: string; updated_at: string
  businesses: { trialing: number; active: number; past_due: number; inactive: number; cancelled: number }
}
export interface AdminPlatformPlanInput {
  name: string; monthly_price: number; trial_days: number; landing_features: string[]; active: boolean
}
export async function listAdminPlatformPlans(token: string, signal?: AbortSignal) {
  return (await request<AdminPlatformPlan[]>('/api/v1/admin/platform-plans', { token, signal })).data
}
export async function updateAdminPlatformPlan(token: string, id: string, input: AdminPlatformPlanInput) {
  return (await request<AdminPlatformPlan>(`/api/v1/admin/platform-plans/${encodeURIComponent(id)}`, { token, method: 'PUT', body: input })).data
}
export async function getAdminPlatformInvoiceDocument(token: string, id: string) {
  return (await request<PlatformInvoiceDocument>(`/api/v1/admin/platform-invoices/${encodeURIComponent(id)}/document`, { token })).data
}
export async function getPlatformInvoiceSettings(token: string, signal?: AbortSignal) {
  return (await request<PlatformSeller>('/api/v1/admin/platform-settings/invoice', { token, signal })).data
}
export async function updatePlatformInvoiceSettings(token: string, input: PlatformSeller) {
  return (await request<PlatformSeller>('/api/v1/admin/platform-settings/invoice', { token, method: 'PUT', body: input })).data
}
export async function uploadPlatformLogo(token: string, file: File) {
  const form = new FormData()
  form.append('logo', file)
  return (await request<BusinessLogoDTO>('/api/v1/admin/platform-settings/invoice/logo', { method: 'POST', token, body: form })).data
}
export async function removePlatformLogo(token: string) {
  await request<null>('/api/v1/admin/platform-settings/invoice/logo', { method: 'DELETE', token })
}
/** PayLanggan's own Xendit key, described without revealing it. */
export interface PlatformGatewaySummary {
  source: 'database' | 'env' | 'none'
  provider: 'xendit'
  environment?: 'sandbox' | 'production'
  key_hint?: string
  status?: 'verified' | 'unchecked'
  updated_at?: string
  updated_by_name?: string
  previous_valid_until?: string
  webhook_url: string
  mock: boolean
}
export interface PlatformGatewayInput {
  environment: 'sandbox' | 'production'
  xendit_secret_key: string
  xendit_callback_token: string
  totp_code: string
}
export async function getPlatformGateway(token: string, signal?: AbortSignal) {
  return (await request<PlatformGatewaySummary>('/api/v1/admin/platform-settings/payment-gateway', { token, signal })).data
}
export async function savePlatformGateway(token: string, input: PlatformGatewayInput) {
  return (await request<PlatformGatewaySummary>('/api/v1/admin/platform-settings/payment-gateway', { token, method: 'PUT', body: input })).data
}
export async function removePlatformGateway(token: string, totpCode: string) {
  return (await request<PlatformGatewaySummary>('/api/v1/admin/platform-settings/payment-gateway/remove', { token, method: 'POST', body: { totp_code: totpCode } })).data
}
export function listAdminPlatformInvoices(token: string, query: { page?: number; status?: string }, signal?: AbortSignal) {
  return adminList<AdminPlatformInvoice>(token, '/platform-invoices', query, signal)
}
export async function markPlatformInvoicePaid(token: string, id: string, note: string) {
  return (await request<AdminPlatformInvoice>(`/api/v1/admin/platform-invoices/${encodeURIComponent(id)}/mark-paid`, { token, method: 'POST', body: { note } })).data
}
export function listAdminPlatformCharges(token: string, query: { page?: number; kind?: 'autopay' | 'checkout'; status?: string }, signal?: AbortSignal) {
  return adminList<AdminCharge>(token, '/platform-charges', query, signal)
}
export async function resolvePlatformCharge(token: string, id: string, outcome: 'succeeded' | 'failed', note: string) {
  await request<null>(`/api/v1/admin/platform-charges/${encodeURIComponent(id)}/resolve`, { token, method: 'POST', body: { outcome, note } })
}
export async function getAdminHealth(token: string, signal?: AbortSignal) {
  return (await request<AdminHealth>('/api/v1/admin/health', { token, signal })).data
}
export function listAdminActivity(token: string, query: { page?: number; business_id?: string }, signal?: AbortSignal) {
  return adminList<AdminActivityEntry>(token, '/activity', query, signal)
}
export async function listAdminTeam(token: string, signal?: AbortSignal) {
  return (await request<AdminTeamMember[] | null>('/api/v1/admin/team', { token, signal })).data ?? []
}
export async function createSuperAdmin(token: string, name: string, email: string) {
  return (await request<AdminTeamMember & { password: string }>('/api/v1/admin/team', { token, method: 'POST', body: { name, email } })).data
}
export async function deactivateSuperAdmin(token: string, id: string) {
  return (await request<AdminTeamMember>(`/api/v1/admin/team/${encodeURIComponent(id)}/deactivate`, { token, method: 'POST' })).data
}

// Customer portal (/portal/:site). Its token is the customer's portal session,
// not the dashboard session, so a 401 here never signs a dashboard user out.
export interface PortalInvoice {
  id: string; invoice_number: string; amount: number; status: string; plan_name: string
  due_date: string | null; paid_at: string | null; created_at: string
}
export interface PortalSubscription {
  id: string; plan: string; price: number; status: string; cycle: string
  start_date: string; next_billing_date: string | null; trial_ends_at: string | null
}
export interface PortalOverview {
  business_name: string; email: string; subscriptions: PortalSubscription[]; invoices: PortalInvoice[]
  subscription_total: number; invoice_total: number
}
export interface PortalInvoiceDetail {
  invoice: PortalInvoice
  items: { id: string; description: string; quantity: number; subtotal: number }[]
}
export async function portalRequest<T>(site: string, path: string, options: { token?: string; body?: unknown; signal?: AbortSignal } = {}): Promise<T> {
  const { data } = await request<T>(`/api/v1/portal/${encodeURIComponent(site)}${path}`, {
    method: options.body === undefined ? 'GET' : 'POST', token: options.token, body: options.body, signal: options.signal,
    cache: 'no-store', signOutOnUnauthorized: false,
  })
  return data
}
