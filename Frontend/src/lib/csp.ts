// Content-Security-Policy for the built app. vite.config.ts puts it in
// index.html as a <meta> tag at build time, so connect-src names the exact
// API origin (VITE_API_URL). frame-ancestors cannot be set by a meta tag; it
// is a response header in vercel.json.

/** Origins the card payment gateways load scripts, requests and frames from. */
const midtrans = ['https://api.midtrans.com', 'https://api.sandbox.midtrans.com']
// xendit-components-web: secure iframe on assets.xendit.co, API on
// checkout-ui-gateway.xendit.co, error reporting on log.xendit.co.
const xendit = ['https://assets.xendit.co', 'https://checkout-ui-gateway.xendit.co', 'https://log.xendit.co']

/** Origin of an absolute http(s) URL, or an error for anything else. */
export function apiOrigin(apiUrl: string): string {
  const url = new URL(apiUrl)
  if (url.protocol !== 'https:' && url.protocol !== 'http:') throw new Error(`VITE_API_URL harus http(s): ${apiUrl}`)
  return url.origin
}

export function contentSecurityPolicy(apiUrl: string): string {
  const api = apiOrigin(apiUrl)
  const directives: Record<string, string[]> = {
    'default-src': ["'self'"],
    // No inline or eval'd script: an injected script cannot run, which is
    // what protects the session stored in the browser.
    'script-src': ["'self'", ...midtrans],
    // React and the gateway forms set inline styles; fonts come from Google.
    'style-src': ["'self'", "'unsafe-inline'", 'https://fonts.googleapis.com'],
    'font-src': ["'self'", 'data:', 'https://fonts.gstatic.com'],
    // Business logos may be on the API, the asset storage or a data: URL.
    'img-src': ["'self'", 'data:', 'blob:', 'https:', api],
    'connect-src': ["'self'", api, ...midtrans, ...xendit],
    // Gateway forms and 3-D Secure pages from the card issuer's bank, whose
    // host is not known in advance.
    'frame-src': ["'self'", 'https:'],
    'worker-src': ["'self'", 'blob:'],
    'object-src': ["'none'"],
    'base-uri': ["'self'"],
    // 3-D Secure may post to the bank's page.
    'form-action': ["'self'", 'https:'],
  }
  return Object.entries(directives)
    .map(([name, sources]) => `${name} ${[...new Set(sources)].join(' ')}`)
    .join('; ')
}
