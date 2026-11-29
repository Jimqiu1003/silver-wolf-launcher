import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// 产物由 Go 侧 //go:embed all:frontend/dist 嵌入。
// 相对路径构建，便于资源服务器从 / 提供服务。
export default defineConfig({
  plugins: [svelte()],
  base: './',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    target: 'es2020',
    assetsInlineLimit: 0,
    rollupOptions: {
      // /wails/runtime.js 只在 Wails 的 WebView 里存在（由资源服务器提供），
      // 构建期无法解析，必须显式外部化，否则构建会失败。
      external: [/^\/wails\//],
    },
  },
})
