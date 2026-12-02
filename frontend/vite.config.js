import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath } from 'node:url'

const envDir = fileURLToPath(new URL('..', import.meta.url))

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, envDir, '')
  const port = Number(process.env.FRONTEND_PORT || env.FRONTEND_PORT || 5173)
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    throw new Error('FRONTEND_PORT must be an integer between 1 and 65535')
  }
  return {
    envDir,
    plugins: [vue()],
    server: { port, strictPort: true },
    preview: { port, strictPort: true },
  }
})
