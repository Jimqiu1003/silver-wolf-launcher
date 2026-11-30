import { defineConfig } from 'vitest/config'

// 与 vite.config.ts 分开：构建配置里 external 掉了 /wails/runtime.js，
// 而测试只覆盖纯函数，不需要那份配置。
export default defineConfig({
  test: {
    include: ['src/**/*.test.ts'],
    environment: 'node',
  },
})
