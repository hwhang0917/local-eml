import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import { readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { gzipSync } from 'node:zlib'
import { thirdPartyNotices } from './third-party/notices.ts'

// The HWP renderer is a 28 MB WASM module. Ship it gzipped (~10 MB) so the
// Go binary that embeds dist/ doesn't grow by the full size; the server
// sends it with Content-Encoding: gzip (internal/server/spa.go).
const gzipWasm = {
  name: 'gzip-wasm',
  apply: 'build' as const,
  closeBundle() {
    const dir = join(import.meta.dirname, 'dist', 'assets')
    for (const f of readdirSync(dir)) {
      if (!f.endsWith('.wasm')) continue
      const p = join(dir, f)
      writeFileSync(`${p}.gz`, gzipSync(readFileSync(p), { level: 9 }))
      rmSync(p)
    }
  },
}

export default defineConfig({
  plugins: [vue(), tailwindcss(), gzipWasm, thirdPartyNotices()],
  css: {
    postcss: {
      plugins: [
        {
          // The font packages ship font-display: swap, and the late Pretendard
          // subset swaps reflow every Korean glyph (CLS 0.35 in Lighthouse).
          // 'optional' still uses the font when it loads within the block
          // window — instant on localhost — but never swaps after paint.
          postcssPlugin: 'font-display-optional',
          AtRule: {
            'font-face': (rule: { walkDecls: (name: string, cb: (d: { value: string }) => void) => void }) => {
              // Noto Sans JP and SC come as about 100 unicode-range slices
              // each, fetched as their characters first appear. 'optional'
              // would leave every late slice on the fallback font for good,
              // mixing two typefaces; these swap in instead. CJK glyphs are
              // all one em wide in either font, so the swap moves nothing.
              // The reading fonts (Atkinson, OpenDyslexic) swap too: someone
              // picked them on purpose, so they must show on the first visit.
              let sliced = false
              rule.walkDecls('font-family', (d) => { sliced = /Noto Sans (JP|SC)|Atkinson|OpenDyslexic/.test(d.value) })
              rule.walkDecls('font-display', (d) => { d.value = sliced ? 'swap' : 'optional' })
              // @fontsource lists a .woff fallback after each .woff2. Every
              // browser local-eml supports reads woff2, so the .woff copies
              // were never fetched; dropping them keeps them out of dist/ and
              // the Go binary (~470 kB).
              rule.walkDecls('src', (d) => {
                d.value = d.value.replace(/,\s*url\([^)]*\.woff\)\s*format\(['"]?woff['"]?\)/g, '')
              })
            },
          },
        },
      ],
    },
  },
  resolve: {
    alias: {
      '@': new URL('./src', import.meta.url).pathname,
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': { target: 'http://127.0.0.1:7878', changeOrigin: false },
      '/healthz': 'http://127.0.0.1:7878',
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            // The Vue runtime, router and i18n load on every page and change
            // only on dependency bumps, so keep them out of the app chunk.
            // Only libraries the shell imports eagerly belong here: a group
            // pulls every matching module into one eagerly loaded chunk, so a
            // broad /node_modules/ test would undo the lazy preview libraries.
            {
              name: 'vue',
              test: /node_modules[\\/](@vue|vue|vue-router|vue-i18n|@intlify)[\\/]/,
              priority: 10,
            },
          ],
        },
      },
    },
  },
})
