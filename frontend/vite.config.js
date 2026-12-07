import { mkdirSync, writeFileSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite-plus'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

// The reqfire console.
// - vp build → ../web/dist (embedded in the Go binary by web/embed.go)
// - vp dev   → proxies /api to `reqfire serve` (127.0.0.1:8080)
const distDir = fileURLToPath(new URL('../web/dist/', import.meta.url))

export default defineConfig({
  plugins: [
    vue(),
    tailwindcss(),
    // go:embed needs a file in web/dist even without a build
    {
      name: 'gitkeep',
      closeBundle: () => {
        mkdirSync(distDir, { recursive: true })
        writeFileSync(distDir + '.gitkeep', '')
      },
    },
  ],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  build: { outDir: '../web/dist', emptyOutDir: true, chunkSizeWarningLimit: 900 },
  server: { port: 5173, proxy: { '/api': { target: 'http://127.0.0.1:8080', changeOrigin: true } } },
  fmt: { singleQuote: true, semi: false, printWidth: 140 },
})
