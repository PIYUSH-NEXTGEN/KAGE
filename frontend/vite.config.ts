import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// Local development: the Vite dev server forwards API calls to the Go API, so
// the browser stays on one origin and no CORS setup is needed.
const apiTarget = 'http://localhost:8080'

export default defineConfig({
  // Read VITE_* variables from the repo-root .env file.
  envDir: '..',
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      '/api': apiTarget,
      '/healthz': apiTarget,
      '/readyz': apiTarget,
    },
  },
})
