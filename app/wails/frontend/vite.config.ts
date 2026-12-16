import { defineConfig } from 'vitest/config'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import wails from '@wailsio/runtime/plugins/vite'
import { cpSync, createReadStream, existsSync, statSync } from 'node:fs'
import { join, normalize, resolve } from 'node:path'
import { searchForWorkspaceRoot, type Plugin } from 'vite'

// Excalidraw's fonts (decision 0088), served at /fonts/ in development and
// copied into the build, so drawings need no network. Xiaolai (13 MB, for
// Chinese, Japanese and Korean) is left out: such text uses a system font.
const fonts = resolve('node_modules/@excalidraw/excalidraw/dist/prod/fonts')
const leftOut = /^Xiaolai(\/|$)/

function excalidrawFonts(): Plugin {
  return {
    name: 'life-excalidraw-fonts',
    configureServer(server) {
      server.middlewares.use('/fonts/', (req, res, next) => {
        const rel = normalize(decodeURIComponent((req.url ?? '').split('?')[0])).replace(/^[/\\]+/, '')
        const file = join(fonts, rel)
        if (rel.startsWith('..') || leftOut.test(rel) || !existsSync(file) || !statSync(file).isFile()) return next()
        res.setHeader('Content-Type', rel.endsWith('.woff2') ? 'font/woff2' : 'application/octet-stream')
        createReadStream(file).pipe(res)
      })
    },
    writeBundle(options) {
      const out = options.dir ?? 'dist'
      cpSync(fonts, join(out, 'fonts'), { recursive: true, filter: (src) => !leftOut.test(src.slice(fonts.length + 1)) })
    },
  }
}

// hunspell-wasm (decision 0094) imports fs/promises and module on its Node
// path only: in the app they are empty, without the build's warnings.
function hunspellNodeStubs(): Plugin {
  const stub = '\0life-node-stub'
  return {
    name: 'life-hunspell-node-stubs',
    enforce: 'pre',
    resolveId(id, importer) {
      if ((id === 'fs/promises' || id === 'module') && importer?.includes('/node_modules/hunspell-wasm/')) return stub
      return null
    },
    load(id) {
      return id === stub ? 'export default {}; export const readFile = undefined; export const createRequire = undefined;' : null
    },
  }
}

export default defineConfig({
  server: {
    host: '127.0.0.1',
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
    // The translations are app/locales, shared with the Go services (decision 0097).
    fs: { allow: [searchForWorkspaceRoot(process.cwd()), resolve('../../locales')] },
  },
  plugins: [svelte(), wails('./bindings'), excalidrawFonts(), hunspellNodeStubs()],
  worker: { format: 'es', plugins: () => [hunspellNodeStubs()] },
  // Loaded from the app's own assets: size is not a network cost. The
  // drawing pad (Excalidraw, React) is a chunk of its own, loaded when opened.
  build: {
    chunkSizeWarningLimit: 3000,
    rolldownOptions: {
      // Excalidraw's React libraries mark modules "use client", a hint for
      // React server rendering that a client-only bundle drops: not a problem.
      onwarn(warning, warn) {
        if (warning.code === 'MODULE_LEVEL_DIRECTIVE' && warning.message.includes('use client')) return
        warn(warning)
      },
    },
  },
  test: {
    include: ['src/**/*.test.ts'],
    // Calendar tests need a zone with DST changes.
    env: { TZ: 'Europe/Brussels' },
  },
})
