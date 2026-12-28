import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  server: {
    // The API sends no CORS headers, so the browser must see a single origin.
    proxy: { '/api': process.env.API_URL ?? 'http://localhost:3001' },
  },
})
