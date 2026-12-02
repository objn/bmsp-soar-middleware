import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath } from 'node:url'

const envDir = fileURLToPath(new URL('..', import.meta.url))

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, envDir, '')
  const prefixDomain = (process.env.PREFIX_DOMAIN ?? env.PREFIX_DOMAIN ?? '').trim().replace(/\/+$/, '')
  if (prefixDomain) {
    const url = new URL(prefixDomain)
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password || url.search || url.hash) throw new Error('PREFIX_DOMAIN must be an HTTP(S) base URL without credentials, query, or fragment')
  }
  const port = Number(process.env.FRONTEND_PORT || env.FRONTEND_PORT || 5173)
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    throw new Error('FRONTEND_PORT must be an integer between 1 and 65535')
  }
  return {
    base: './',
    envDir,
    define: { 'import.meta.env.PREFIX_DOMAIN': JSON.stringify(prefixDomain) },
    plugins: [vue()],
    server: { port, strictPort: true },
    preview: { port, strictPort: true },
  }
})
