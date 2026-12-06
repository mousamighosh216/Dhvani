import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const productionEnv = loadEnv('production', process.cwd(), '')
  const apiBaseUrl = (mode === 'development'
    ? 'http://localhost:8080'
    : (env.VITE_API_BASE_URL || productionEnv.VITE_API_BASE_URL || '')).replace(/\/+$/, '')

  return {
    plugins: [react()],
    server: {
      proxy: apiBaseUrl ? { '/api': { target: apiBaseUrl, changeOrigin: true } } : {},
    },
  }
})
