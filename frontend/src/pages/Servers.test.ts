import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('../lib/api', () => ({
  api: {
    testLocalServer: vi.fn(),
    serverLog: vi.fn(),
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

it('缺少客户端、版本不匹配或没有确认回环监听时不可测试', async () => {
  const s = state()
  const onRefresh = vi.fn()
  const page = render(Servers, { state: s, onRefresh })
  const button = screen.getByRole('button', { name: '测试服务端' }) as HTMLButtonElement
  expect(button.disabled).toBe(true)
  expect(button.title).toMatch(/版本/)
  for (const overrides of [
    { client: { ...s.client, ready: false } },
    { net: { ...s.net, loopbackOnly: false } },
    { ports: { ...s.ports, mismatch: true } },
  ]) {
    await page.rerender({ state: state({ compatible:true, ...overrides }), onRefresh })
    expect(button.disabled).toBe(true)
  }
})

it('仅在空闲且状态有效时允许自检，提交中不能重复请求',async()=>{
  const onRefresh=vi.fn().mockResolvedValue(undefined)
  const compatible=state({compatible:true,declared:'4.8.0'})
  let finish!:(msg:string)=>void
  vi.mocked(api.testLocalServer).mockImplementation(()=>new Promise(resolve=>finish=resolve))
  const p=render(Servers,{state:compatible,stale:true,onRefresh})
  const button=screen.getByText('测试服务端') as HTMLButtonElement
  expect(button.disabled).toBe(true)
  await p.rerender({state:{...compatible,running:{...compatible.running,game:true}},stale:false,onRefresh})
  expect(button.disabled).toBe(true)
  await p.rerender({state:compatible,stale:false,onRefresh})
  await fireEvent.click(button)
  expect(button.disabled).toBe(true)
  await fireEvent.click(button)
  expect(api.testLocalServer).toHaveBeenCalledTimes(1)
  finish('调度通过，已停止')
  await screen.findByText('调度通过，已停止')
  expect(onRefresh).toHaveBeenCalledTimes(1)
  expect(button.disabled).toBe(false)
})
