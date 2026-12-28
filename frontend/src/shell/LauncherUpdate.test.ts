import { cleanup, fireEvent, render } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// 更新面板的交互契约：
//   · 「应用并重启」只有在下载记录通过签名与校验时才可点
//   · 它是让程序退出重启的动作，必须先确认，不能点一下就执行
//   · 下载期间要能看到进度，而不是一个静止的「下载中…」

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
import { api } from '../lib/api'
import type { State } from '../lib/types'

const applyUpdate = api.applyUpdate as unknown as ReturnType<typeof vi.fn>

afterEach(cleanup)
beforeEach(() => {
  applyUpdate.mockReset()
  applyUpdate.mockResolvedValue({ version: '0.9.10', stage: 'applying', message: '程序即将退出并完成更新' })
})

const STATUS = {
  checkedAt: '2026-12-05T12:00:00Z',
  channel: 'release',
  current: '0.9.10',
  latest: '0.9.11',
  available: true,
  url: 'https://example.invalid/releases/tag/v0.9.11',
  notes: '',
  error: '',
}

function stateWith(patch: Record<string, unknown>): State {
  return {
    version: '0.9.10',
    update: STATUS,
    updateTrustConfigured: true,
    canRollback: true,
    running: { session: false, sessionPhase: 'idle' },
    ...patch,
  } as unknown as State
}

function findButton(label: string): HTMLButtonElement | undefined {
  return Array.from(document.querySelectorAll('button')).find((b) =>
    (b.textContent ?? '').includes(label),
  ) as HTMLButtonElement | undefined
}

function applyButton(): HTMLButtonElement {
  const el = findButton('应用并重启')
  if (!el) throw new Error('找不到「应用并重启」按钮')
  return el
}

describe('更新面板的按钮闸门', () => {
  it('已下载且已签名时允许应用', () => {
    render(LauncherUpdate, {
      props: {
        state: stateWith({ updateStaged: { version: '0.9.11', signed: true, verified: true } }),
        onRefresh: async () => {},
      },
    })
    expect(applyButton().disabled).toBe(false)
  })

  it('没有下载记录时不出现应用按钮，只给下载', () => {
    render(LauncherUpdate, {
      props: { state: stateWith({}), onRefresh: async () => {} },
    })
    expect(findButton('应用并重启')).toBeUndefined()
    expect(findButton('下载并校验')?.disabled).toBe(false)
  })

  it('下载记录未通过签名时不允许应用', () => {
    render(LauncherUpdate, {
      props: {
        state: stateWith({ updateStaged: { version: '0.9.11', signed: false, verified: true } }),
        onRefresh: async () => {},
      },
    })
    expect(applyButton().disabled).toBe(true)
  })

  it('会话运行中不允许应用', () => {
    render(LauncherUpdate, {
      props: {
        state: stateWith({
          updateStaged: { version: '0.9.11', signed: true, verified: true },
          running: { session: true, sessionPhase: 'running' },
        }),
        onRefresh: async () => {},
      },
    })
    expect(applyButton().disabled).toBe(true)
  })
})

describe('更新面板的确认与进度', () => {
  it('点「应用并重启」先确认，不直接重启', async () => {
    render(LauncherUpdate, {
      props: {
        state: stateWith({ updateStaged: { version: '0.9.11', signed: true, verified: true } }),
        onRefresh: async () => {},
      },
    })
    await fireEvent.click(applyButton())
    expect(applyUpdate).not.toHaveBeenCalled()
    expect(document.querySelector('[role="alertdialog"]')?.textContent).toContain('重启')

    const confirmBtn = findButton('确认应用并重启')
    expect(confirmBtn).toBeTruthy()
    await fireEvent.click(confirmBtn!)
    expect(applyUpdate).toHaveBeenCalledTimes(1)
  })

  it('取消后回到原状态，不执行', async () => {
    render(LauncherUpdate, {
      props: {
        state: stateWith({ updateStaged: { version: '0.9.11', signed: true, verified: true } }),
        onRefresh: async () => {},
      },
    })
    await fireEvent.click(applyButton())
    const cancel = findButton('取消')
    expect(cancel).toBeTruthy()
    await fireEvent.click(cancel!)
    expect(document.querySelector('[role="alertdialog"]')).toBeNull()
    expect(applyUpdate).not.toHaveBeenCalled()
  })

  it('下载中显示进度条与字节数', () => {
    render(LauncherUpdate, {
      props: {
        state: stateWith({ updateDownload: { stage: 'downloading', done: 5 * 1024 * 1024, total: 10 * 1024 * 1024 } }),
        onRefresh: async () => {},
      },
    })
    const bar = document.querySelector('[role="progressbar"]')
    expect(bar?.getAttribute('aria-valuenow')).toBe('50')
    expect(document.body.textContent).toContain('5.0 MB')
    expect(findButton('下载并校验')).toBeUndefined()
  })

  it('还没检查过时不重复说两遍「尚未检查」', () => {
    render(LauncherUpdate, {
      props: { state: stateWith({ update: { ...STATUS, latest: '', available: false } }), onRefresh: async () => {} },
    })
    const text = document.body.textContent ?? ''
    expect(text).toContain('还没检查过上游')
    // 只允许出现一次：状态句说过了，下面那行再说就是噪音
    expect(text.split('还没检查过上游').length - 1).toBe(1)
  })

  it('校验阶段不假装有百分比', () => {
    render(LauncherUpdate, {
      props: {
        state: stateWith({ updateDownload: { stage: 'verifying', done: 10, total: 10 } }),
        onRefresh: async () => {},
      },
    })
    expect(document.body.textContent).toContain('正在校验签名并解压')
  })
})

it('重启后没有上游缓存时仍可确认已验证版本，状态变化撤销确认', async () => {
  const staged = { version: '0.9.12', signed: true, verified: true }
  const { component } = render(LauncherUpdate, {
    props: { state: stateWith({ update: { ...STATUS, latest: '', available: false }, updateStaged: staged }), onRefresh: async () => {} },
  })
  expect(applyButton().disabled).toBe(false)
  await fireEvent.click(applyButton())
  expect(document.body.textContent).toContain('应用 0.9.12 后')
  await component.$set({ state: stateWith({ updateStaged: { ...staged, version: '0.9.13' } }) })
  expect(findButton('确认应用并重启')).toBeUndefined()
  expect(applyUpdate).not.toHaveBeenCalled()
})

it('未保存的配置阻止两种重启操作', () => {
  render(LauncherUpdate, {
    props: { restartBlock: '有草稿', state: stateWith({ updateStaged: { version: '0.9.12', signed: true, verified: true } }), onRefresh: async () => {} },
  })
  expect(applyButton().disabled).toBe(true)
  expect(findButton('回退上一版')?.disabled).toBe(true)
})
