import { cleanup, render } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'

// 「应用并重启」可不可点，取决于后端快照里的 updateStaged。
// 回归点：组件曾经没把 staged 传给 deriveUpdateView，于是下载成功后按钮仍然禁用，
// 自更新在界面上永远走不完（后端不背这个锅，它只是拒绝未签名的记录）。

vi.mock('../lib/api', () => ({
  api: {
    checkUpdate: vi.fn(),
    downloadUpdate: vi.fn(),
    applyUpdate: vi.fn(),
    rollbackUpdate: vi.fn(),
  },
  errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import LauncherUpdate from './LauncherUpdate.svelte'
import type { State } from '../lib/types'

afterEach(cleanup)

const STATUS = {
  checkedAt: '2026-12-05T12:00:00Z',
  channel: 'release',
  current: '0.9.9',
  latest: '0.9.10',
  available: true,
  url: 'https://example.invalid/releases/tag/v0.9.10',
  notes: '',
  error: '',
}

function stateWith(patch: Record<string, unknown>): State {
  return {
    version: '0.9.9',
    update: STATUS,
    updateTrustConfigured: true,
    running: { session: false, sessionPhase: 'idle' },
    ...patch,
  } as unknown as State
}

function applyButton(): HTMLButtonElement {
  const el = Array.from(document.querySelectorAll('button')).find((b) =>
    (b.textContent ?? '').includes('应用并重启'),
  )
  if (!el) throw new Error('找不到「应用并重启」按钮')
  return el as HTMLButtonElement
}

describe('更新面板的按钮闸门', () => {
  it('已下载且已签名时允许应用', () => {
    render(LauncherUpdate, {
      props: {
        state: stateWith({ updateStaged: { version: '0.9.10', signed: true, verified: true } }),
        onRefresh: async () => {},
      },
    })
    expect(applyButton().disabled).toBe(false)
  })

  it('没有下载记录时不允许应用', () => {
    render(LauncherUpdate, {
      props: { state: stateWith({}), onRefresh: async () => {} },
    })
    expect(applyButton().disabled).toBe(true)
  })

  it('下载记录未通过签名时不允许应用', () => {
    render(LauncherUpdate, {
      props: {
        state: stateWith({ updateStaged: { version: '0.9.10', signed: false, verified: true } }),
        onRefresh: async () => {},
      },
    })
    expect(applyButton().disabled).toBe(true)
  })

  it('会话运行中不允许应用', () => {
    render(LauncherUpdate, {
      props: {
        state: stateWith({
          updateStaged: { version: '0.9.10', signed: true, verified: true },
          running: { session: true, sessionPhase: 'running' },
        }),
        onRefresh: async () => {},
      },
    })
    expect(applyButton().disabled).toBe(true)
  })
})
