import { defineConfig, loadEnv, type Plugin } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { contentSecurityPolicy } from './src/lib/csp.ts'

// The built index.html carries the Content-Security-Policy (src/lib/csp.ts).
// The dev server has none: Vite's live reload needs inline scripts.
function contentSecurityPolicyMeta(apiUrl: string): Plugin {
  return {
    name: 'paylanggan-csp',
    apply: 'build',
    transformIndexHtml: () => [{
      tag: 'meta',
      attrs: { 'http-equiv': 'Content-Security-Policy', content: contentSecurityPolicy(apiUrl) },
      injectTo: 'head-prepend',
    }],
  }
}

// https://vite.dev/config/
export default defineConfig(({ command, mode }) => {
  const env = loadEnv(mode, process.cwd(), 'VITE_')
  if (command === 'build' && mode === 'production' && !env.VITE_API_URL) {
    // Without it the deployed site would call http://localhost:8080 and every
    // request would fail. Set it in .env.production or the hosting dashboard.
    throw new Error('VITE_API_URL belum diisi. Isi dengan URL backend, misalnya https://api.domainmu.com')
  }
  return {
    plugins: [react(), tailwindcss(), contentSecurityPolicyMeta(env.VITE_API_URL || 'http://localhost:8080')],
    server: {
      allowedHosts: env.VITE_ALLOWED_HOST
        ? env.VITE_ALLOWED_HOST.split(',').map((host) => host.trim()).filter(Boolean)
        : [],
    },
  }
})
