import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [vue()],
  server: { proxy: { '^/lab(?:/|$|\\?)': 'http://127.0.0.1:8080' } },
  build: { outDir: '../backend/internal/platform/assets/dist', emptyOutDir: true }
})
