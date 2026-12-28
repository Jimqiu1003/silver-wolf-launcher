import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('../lib/api', () => ({
  api: {
    serverUse: vi.fn(),
    openFolder: vi.fn(),
    checkServerUpdate: vi.fn(),
    installServerUpdate: vi.fn(),
  },
  errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import Servers from './Servers.svelte'
import { api } from '../lib/api'
import type { State } from '../lib/types'

const checkFn = api.checkServerUpdate as unknown as ReturnType<typeof vi.fn>
const installFn = api.installServerUpdate as unknown as ReturnType<typeof vi.fn>

afterEach(cleanup)

function state(over: Partial<State> = {}, update: Record<string, unknown> = {}): State {
  return {
    version: '0.11.0',
    client: { path: '', version: '4.8.0', ready: true, note: '' },
    server: { path: 'D:\\Sandbox\\March7thHoney-4.7.0', version: '4.7.0', ready: true, note: '' },
    declared: '4.7.0',
    compatible: false,
    compatMsg: '',
    servers: [],
    chain: { caPath: '', hookDLL: '', srmiDir: '', modsEnabled: false, modCount: 0, ready: true, problem: '' },
    ports: { httpPort: 21000, gamePort: 23301, httpOpen: false, gameOpen: false, mismatch: false, mismatchMsg: '', httpOwner: 0, gameOwner: 0, ownerMsg: '' },
    net: { notes: [], tunnelUp: false, proxyOn: false, proxyAddr: '', loopbackOnly: true, loopbackMsg: '' },
    running: { game: false, server: false, session: false, gamePid: 0, srvPid: 0, sessionMode: '', sessionPhase: '', sessionPid: 0, sessionMsg: '' },
    serverRun: { running: false, pid: 0, exe: '', dir: '', version: '', mismatch: false, message: '' },
    components: [],
    update: { checkedAt: '', channel: '', current: '0.11.0', latest: '', available: false, url: '', notes: '', error: '' },
    updateTrustConfigured: true,
    canRollback: false,
    serverUpdate: {
      checkedAt: '2026-12-23T12:00:00Z',
      current: '4.7.0',
      latest: '4.8.0',
      tag: 'prod-4.8.0',
      available: true,
      installed: false,
      url: '',
      notes: '',
      published: '',
      assetName: 'win-x64.zip',
      assetUrl: 'https://github.com/Mar7thDev/March7thHoney/releases/download/prod-4.8.0/win-x64.zip',
      size: 79724371,
      sha256: '',
      error: '',
      ...update,
    },
    config: { gamePath: '', serverPath: '', httpPort: 21000, gamePort: 23301, caPath: '', hookDLL: '', proxyPort: 0, srmiDir: '', enableMods: false },
    ...over,
  }
}

describe('Servers 服务端更新', () => {
  it('检查更新调用后端并刷新快照', async () => {
    checkFn.mockResolvedValue({ ...state().serverUpdate, available: true })
    const onRefresh = vi.fn().mockResolvedValue(undefined)
    render(Servers, { state: state(), onRefresh })

    await fireEvent.click(screen.getByRole('button', { name: '检查服务端更新' }))
    await waitFor(() => expect(checkFn).toHaveBeenCalledTimes(1))
    expect(onRefresh).toHaveBeenCalled()
    await screen.findByText(/上游最新正式服 4\.8\.0/)
  })

  it('有更新时显示下载并更新按钮，点击后刷新', async () => {
    installFn.mockReset()
    installFn.mockResolvedValue({ version: '4.8.0', stage: 'done', message: '已更新并切换到 March7thHoney-4.8.0' })
    const onRefresh = vi.fn().mockResolvedValue(undefined)
    render(Servers, { state: state(), onRefresh })

    await fireEvent.click(screen.getByRole('button', { name: '下载并更新到 4.8.0' }))
    await waitFor(() => expect(installFn).toHaveBeenCalledTimes(1))
    expect(onRefresh).toHaveBeenCalled()
    await screen.findByText(/已更新并切换到/)
  })

  it('服务端运行中时禁用更新并说明原因', async () => {
    installFn.mockReset()
    const s = state()
    s.running.server = true
    render(Servers, { state: s, onRefresh: vi.fn() })

    const btn = screen.getByRole('button', { name: '下载并更新到 4.8.0' }) as HTMLButtonElement
    expect(btn.disabled).toBe(true)
    expect(screen.getByText('服务端正在运行，请先停止再更新。')).toBeTruthy()
  })

  it('目标版本已安装时按钮变为切换到该版本', async () => {
    installFn.mockReset()
    render(Servers, { state: state({}, { installed: true }), onRefresh: vi.fn() })
    expect(screen.getByRole('button', { name: '切换到 4.8.0' })).toBeTruthy()
  })

  it('下载中显示进度与阶段', async () => {
    const s = state()
    s.serverUpdateDownload = { stage: 'downloading', done: 20 * 1024 * 1024, total: 80 * 1024 * 1024 }
    render(Servers, { state: s, onRefresh: vi.fn() })
    await screen.findByText(/正在下载服务端 4\.8\.0/)
    expect(screen.getByRole('progressbar', { name: '服务端更新进度' }).getAttribute('aria-valuenow')).toBe('25')
  })
})
