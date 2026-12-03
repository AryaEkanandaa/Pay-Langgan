import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// https://vite.dev/config/
export default defineConfig(({ command, mode }) => {
  const env = loadEnv(mode, process.cwd(), 'VITE_')
  if (command === 'build' && mode === 'production' && !env.VITE_API_URL) {
    // Without it the deployed site would call http://localhost:8080 and every
    // request would fail. Set it in .env.production or the hosting dashboard.
    throw new Error('VITE_API_URL belum diisi. Isi dengan URL backend, misalnya https://api.domainmu.com')
  }
  return {
    plugins: [react(), tailwindcss()],
    server: {
      allowedHosts: env.VITE_ALLOWED_HOST
        ? env.VITE_ALLOWED_HOST.split(',').map((host) => host.trim()).filter(Boolean)
        : [],
    },
  }
})
