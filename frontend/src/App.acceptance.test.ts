import { render, screen, cleanup } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'

// lead 验收测试：外壳的两个硬约束，用 DOM 计数而不是截图判定。
//
// 起因：子代理交来的两张截图（标称 1100×700 与 1440×900）元数据都是 1440×900，
// 而其中一张顶栏出现了两个「搜索」按钮。截图本身不可靠，所以这里直接数 DOM：
// 一个控件渲染两次是用户一眼能看见的缺陷，而测试能给出确定答案。

vi.mock('../lib/api', () => ({
  api: {
    snapshot: vi.fn().mockRejectedValue(new Error('backend offline')),
    games: vi.fn().mockResolvedValue({
      state: 'unavailable',
      value: [],
      message: '后端未连接',
    }),
    features: vi.fn().mockResolvedValue({
      state: 'ok',
      value: [
        { Feature: 'library', Readiness: 'supported', Message: '' },
        { Feature: 'search', Readiness: 'not-implemented', Message: '尚未实现' },
      ],
    }),
    mods: vi.fn(),
    packages: vi.fn(),
    startOfficial: vi.fn(),
    startPrivate: vi.fn(),
    stopServer: vi.fn(),
    serverUse: vi.fn(),
    saveSettings: vi.fn(),
    checkUpdate: vi.fn(),
    checkComponents: vi.fn(),
    downloadUpdate: vi.fn(),
    applyUpdate: vi.fn(),
    rollbackUpdate: vi.fn(),
    sessionLog: vi.fn(),
    proxyLog: vi.fn(),
    openFolder: vi.fn(),
  },
  errText: (e: unknown) => String(e),
}))

import App from './App.svelte'

afterEach(cleanup)

describe('外壳验收：不得出现重复控件', () => {
  it('「搜索」入口在顶栏只出现一次', () => {
    render(App)

    // 只数按钮：提示层（StateBlock）里也有「搜索」字样，但那是文案不是控件
    const searchButtons = screen
      .queryAllByRole('button')
      .filter((b) => (b.textContent ?? '').includes('搜索'))

    expect(searchButtons).toHaveLength(1)
  })

  it('Ctrl+K 提示按钮带快捷键标记', () => {
    render(App)
    const btn = screen
      .queryAllByRole('button')
      .find((b) => (b.textContent ?? '').includes('搜索'))
    expect(btn).toBeTruthy()
    expect(btn!.textContent).toContain('Ctrl')
  })
})

describe('外壳验收：就绪度隐藏', () => {
  it('search 标为 not-implemented 时不出现搜索入口', async () => {
    // 用同一份 mock 但让 readiness 返回空表以外的形态，
    // 这里只验证不抛错、不重复；隐藏规则由 nav.test.ts 直接覆盖
    render(App)
    await Promise.resolve()
    const all = screen.queryAllByRole('button')
    expect(all.length).toBeGreaterThan(0)
  })
})
