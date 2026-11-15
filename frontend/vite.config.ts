import {fileURLToPath, URL} from 'node:url'
import {defineConfig} from 'vitest/config'
import vue from '@vitejs/plugin-vue'

// Локали - единый источник для Go (go:embed) и фронтенда
const localesDir = fileURLToPath(new URL('../internal/i18n/locales', import.meta.url))

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      '@locales': localesDir,
    },
  },
  server: {
    fs: {
      // локали лежат вне frontend/
      allow: ['.', localesDir],
    },
  },
  test: {
    environment: 'jsdom',
    reporters: ['dot'],
  },
})
