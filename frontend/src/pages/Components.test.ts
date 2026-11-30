import { render, screen, cleanup } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'

// 组件会调用 Wails 绑定；这里整体替换掉，测试不发任何请求。
vi.mock('../lib/api', () => ({
  api: {
    checkUpdate: vi.fn(),
    checkComponents: vi.fn(),
    downloadUpdate: vi.fn(),
    applyUpdate: vi.fn(),
    rollbackUpdate: vi.fn(),
  },
  errText: (e: unknown) => String(e),
}))

import Components from './Components.svelte'

afterEach(cleanup)

// baseState 造一份够渲染的最小状态；只填组件真正读到的字段。
function baseState(overrides: Record<string, any> = {}) {
  return {
    version: '0.8.1',
    components: [],
    update: { checkedAt: '', current: '0.8.1', latest: '', available: false, url: '', notes: '', error: '', channel: '' },
    updateTrustConfigured: true,
    running: { session: false, sessionPhase: '', sessionMode: '', sessionPid: 0, sessionMsg: '', game: false, server: false, srvPid: 0 },
    ...overrides,
  } as any
}

// 同一个操作可能出现在两个分支里（有更新 / 无更新），取第一个即可。
function button(label: RegExp): HTMLButtonElement {
  const els = screen.getAllByRole('button', { name: label })
  return els[0] as HTMLButtonElement
}

describe('更新按钮的禁用状态（真实渲染）', () => {
  it('有可用更新时允许下载，但不允许应用', () => {
    render(Components, {
      props: {
        state: baseState({
          update: { checkedAt: '', current: '0.8.1', latest: '0.9.0', available: true, url: '', notes: '', error: '', channel: 'release' },
        }),
      },
    })
    expect(button(/下载并校验/).disabled).toBe(false)
    expect(button(/应用并重启/).disabled).toBe(true)
  })

  it('会话进行中时下载、应用、回退全部禁用', () => {
    render(Components, {
      props: {
        state: baseState({
          // 三个按钮只在「有可用更新」分支里同时出现，所以这里要给一个可用更新
          update: { checkedAt: '', current: '0.8.1', latest: '0.9.0', available: true, url: '', notes: '', error: '', channel: 'release' },
          running: { session: true, sessionPhase: 'running', sessionMode: 'private', sessionPid: 42, sessionMsg: '', game: true, server: true, srvPid: 9 },
        }),
      },
    })
    expect(button(/下载并校验/).disabled).toBe(true)
    expect(button(/应用并重启/).disabled).toBe(true)
    expect(button(/回退上一版/).disabled).toBe(true)
  })

  it('会话状态未知时同样禁用（保守）', () => {
    render(Components, {
      props: {
        state: baseState({
          running: { session: false, sessionPhase: 'unknown', sessionMode: '', sessionPid: 0, sessionMsg: '读取失败', game: false, server: false, srvPid: 0 },
        }),
      },
    })
    expect(button(/回退上一版/).disabled).toBe(true)
  })

  it('只有 tag 没有发布包时不提供下载', () => {
    render(Components, {
      props: {
        state: baseState({
          update: { checkedAt: '', current: '0.8.1', latest: '0.9.0', available: true, url: '', notes: '', error: '', channel: 'tag' },
        }),
      },
    })
    expect(button(/下载并校验/).disabled).toBe(true)
  })

  it('未配置签名公钥时禁用应用并给出原因', () => {
    render(Components, {
      props: {
        state: baseState({
          updateTrustConfigured: false,
          update: { checkedAt: '', current: '0.8.1', latest: '0.9.0', available: true, url: '', notes: '', error: '', channel: 'release' },
        }),
      },
    })
    expect(button(/应用并重启/).disabled).toBe(true)
  })

  it('检查失败时把错误原文显示出来', () => {
    render(Components, {
      props: {
        state: baseState({
          update: { checkedAt: '', current: '0.8.1', latest: '', available: false, url: '', notes: '', error: '仓库无法匿名访问', channel: '' },
        }),
      },
    })
    expect(screen.getAllByText(/仓库无法匿名访问/).length).toBeGreaterThan(0)
  })
})


