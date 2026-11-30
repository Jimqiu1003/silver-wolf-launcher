import { svelte } from '@sveltejs/vite-plugin-svelte'
import { defineConfig } from 'vitest/config'

// 组件测试需要 jsdom 与 Svelte 编译插件；
// 纯函数测试在 jsdom 下同样能跑，所以这里统一用 jsdom，不再分两套配置。
export default defineConfig({
  plugins: [svelte({ hot: false })],
  resolve: {
    // @testing-library/svelte 依赖 browser 条件解析
    conditions: ['browser'],
  },
  test: {
    include: ['src/**/*.test.ts'],
    environment: 'jsdom',
    globals: true,
  },
})
