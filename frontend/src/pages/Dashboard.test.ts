import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// 总览的核心行为：会话运行中必须挡住启动、版本未知要说"未知"、活动为空要有空态。
// 这三条对应 P3 验收 F2 / F3 / F4，用真实渲染判定而不是看截图。

vi.mock('../lib/api', () => ({
  api: {
    startPrivate: vi.fn(),
    startOfficial: vi.fn(),
    stopServer: vi.fn(),
    sessionLog: vi.fn(),
    openFolder: vi.fn(),
    checkUpdate: vi.fn(),
    artwork: vi.fn(),
    activity: vi.fn(),
  },
  errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import Dashboard from './Dashboard.svelte'
import { api } from '../lib/api'
import type { GameEntry } from '../lib/view'

const startPrivate = api.startPrivate as unknown as ReturnType<typeof vi.fn>
const startOfficial = api.startOfficial as unknown as ReturnType<typeof vi.fn>
const stopServer = api.stopServer as unknown as ReturnType<typeof vi.fn>
const artworkFn = api.artwork as unknown as ReturnType<typeof vi.fn>
const activityFn = api.activity as unknown as ReturnType<typeof vi.fn>

afterEach(cleanup)

const GAME: GameEntry = {
  id: 'hsr',
  name: '崩坏：星穹铁道',
  capabilities: ['profile', 'mod-injection', 'external-server'],
  missingCapabilities: [],
  installs: {
    state: 'ok',
    value: [
      {
        id: 'hsr-1',
        root: 'D:\\Games\\HSR',
        executable: 'D:\\Games\\HSR\\StarRail.exe',
        version: { state: 'ok', value: '3.1.0' },
        valid: true,
      },
    ],
  },
}

/** 版本读不到的游戏：installs 是 unavailable，不是空数组。 */
const GAME_NO_VERSION: GameEntry = {
  ...GAME,
  installs: { state: 'unavailable', value: [], message: '未检测到安装；请在「安装」中指定游戏目录' },
}

function baseState(over: Record<string, any> = {}) {
  return {
    version: '0.9.5',
    client: { path: 'D:\\Games\\HSR', version: '3.1.0', ready: true, note: '' },
    server: { path: 'D:\\Servers\\hsr', version: '3.1.0', ready: true, note: '' },
    declared: '3.1.0',
    compatible: true,
    compatMsg: '一致',
    servers: [],
    chain: {
      caPath: '',
      hookDLL: '',
      srmiDir: '',
      modsEnabled: false,
      modCount: 0,
      ready: true,
      problem: '',
    },
    ports: {
      httpPort: 443,
      gamePort: 23301,
      httpOpen: false,
      gameOpen: false,
      mismatch: false,
      mismatchMsg: '',
      httpOwner: 0,
      gameOwner: 0,
      ownerMsg: '',
    },
    net: { notes: [], tunnelUp: false, proxyOn: false, proxyAddr: '', loopbackOnly: true, loopbackMsg: '' },
    running: {
      game: false,
      server: false,
      session: false,
      gamePid: 0,
      srvPid: 0,
      sessionMode: '',
      sessionPhase: '',
      sessionPid: 0,
      sessionMsg: '',
    },
    serverRun: { running: false, pid: 0, exe: '', dir: '', version: '', mismatch: false, message: '' },
    components: [],
    update: { checkedAt: '', channel: '', current: '0.9.5', latest: '', available: false, url: '', notes: '', error: '' },
    updateTrustConfigured: true,
    config: {
      gamePath: '',
      serverPath: '',
      httpPort: 443,
      gamePort: 23301,
      caPath: '',
      hookDLL: '',
      proxyPort: 0,
      srmiDir: '',
      enableMods: false,
    },
    ...over,
  } as any
}

function renderDash(props: Record<string, unknown> = {}) {
  return render(Dashboard, {
    props: {
      state: baseState(),
      game: GAME,
      onRefresh: vi.fn(async () => {}),
      ...props,
    },
  })
}

beforeEach(() => {
  startPrivate.mockReset().mockResolvedValue('已启动')
  startOfficial.mockReset().mockResolvedValue('已打开官方客户端')
  stopServer.mockReset().mockResolvedValue('已停止')
  const pendingImage = { State: 'unavailable', Message: '素材服务尚未就绪', Value: null }
  artworkFn.mockReset().mockResolvedValue({
    GameID: 'hsr',
    Hero: pendingImage,
    Card: pendingImage,
  })
  activityFn.mockReset().mockResolvedValue({ State: 'unavailable', Value: null, Message: '还没有操作记录' })
  ;(api.sessionLog as unknown as ReturnType<typeof vi.fn>).mockReset().mockResolvedValue('')
})

describe('启动中心', () => {
  it('运行中的服务端与配置不一致时不显示版本一致', () => {
    const state = baseState()
    renderDash({
      state: {
        ...state,
        compatible: true,
        serverRun: {
          ...state.serverRun,
          running: true,
          mismatch: true,
          message: '运行中的服务端与配置指向的目录不一致',
        },
      },
    })
    expect(screen.getByText('运行目标不一致')).toBeTruthy()
    expect(screen.queryByText('版本一致')).toBeNull()
  })


  it('空闲时两个主操作都可用', async () => {
    renderDash()
    const priv = screen.getByRole('button', { name: '启动私服' }) as HTMLButtonElement
    const off = screen.getByRole('button', { name: '官方客户端' }) as HTMLButtonElement
    expect(priv.disabled).toBe(false)
    expect(off.disabled).toBe(false)
    await waitFor(() => expect(activityFn).toHaveBeenCalled())
  })

  it('会话运行中时启动按钮禁用并说明原因', async () => {
    renderDash({
      state: baseState({
        running: {
          game: false,
          server: true,
          session: true,
          gamePid: 0,
          srvPid: 99,
          sessionMode: 'private',
          sessionPhase: 'running',
          sessionPid: 4242,
          sessionMsg: '',
        },
      }),
    })

    const priv = screen.getByRole('button', { name: '会话进行中' }) as HTMLButtonElement
    const off = screen.getByRole('button', { name: '官方客户端' }) as HTMLButtonElement
    expect(priv.disabled).toBe(true)
    expect(off.disabled).toBe(true)
    expect(screen.getByText('已有会话进行中')).toBeTruthy()
  })

  it('会话状态未知时也禁用（保守），而不是当成空闲', async () => {
    renderDash({
      state: baseState({
        running: {
          game: false,
          server: false,
          session: false,
          gamePid: 0,
          srvPid: 0,
          sessionMode: '',
          sessionPhase: 'unknown',
          sessionPid: 0,
          sessionMsg: '',
        },
      }),
    })
    const priv = screen.getByRole('button', { name: '状态未知' }) as HTMLButtonElement
    expect(priv.disabled).toBe(true)
    expect(screen.getByText(/会话状态未知/)).toBeTruthy()
  })

  it('点启动私服会调用 api.startPrivate', async () => {
    renderDash()
    await fireEvent.click(screen.getByRole('button', { name: '启动私服' }))
    expect(startPrivate).toHaveBeenCalledTimes(1)
    expect(await screen.findByText('已启动')).toBeTruthy()
  })

  it('有阻断项时私服禁用、官方仍可用，并列出阻断项', async () => {
    renderDash({
      state: baseState({
        chain: {
          caPath: '',
          hookDLL: '',
          srmiDir: '',
          modsEnabled: false,
          modCount: 0,
          ready: false,
          problem: '根证书未安装',
        },
      }),
    })
    expect((screen.getByRole('button', { name: '启动私服' }) as HTMLButtonElement).disabled).toBe(true)
    expect((screen.getByRole('button', { name: '官方客户端' }) as HTMLButtonElement).disabled).toBe(false)
    expect(screen.getByText('启动前需要处理')).toBeTruthy()
    expect(screen.getByText('根证书未安装')).toBeTruthy()
  })
})

describe('游戏身份', () => {
  it('显示游戏名与版本', async () => {
    renderDash()
    expect(screen.getByRole('heading', { name: '崩坏：星穹铁道' })).toBeTruthy()
    expect(screen.getByText('版本 3.1.0')).toBeTruthy()
    await waitFor(() => expect(activityFn).toHaveBeenCalled())
  })

  it('版本读不到时显示「版本未知」，不是空字符串', async () => {
    renderDash({ game: GAME_NO_VERSION })
    expect(screen.getByText('版本未知')).toBeTruthy()
  })

  it('没有当前游戏时给中性占位而不是崩溃', async () => {
    renderDash({ game: null })
    expect(screen.getByRole('heading', { name: '尚未选择游戏' })).toBeTruthy()
    expect(screen.getByText('版本未知')).toBeTruthy()
  })
})

describe('最近活动', () => {
  it('空时显示空态，不留白', async () => {
    renderDash()
    expect(await screen.findByText('还没有活动记录')).toBeTruthy()
  })

  it('有记录时按条目渲染', async () => {
    // 夹具用**后端真实序列化形状**（camelCase）。P3 时这里写的是 PascalCase，
    // 于是"字段读成 undefined"这个缺陷被假形状掩盖了，直到真机跑起来才暴露。
    activityFn.mockResolvedValue({
      state: 'ok',
      value: [
        {
          id: '1',
          kind: 'session.start.private',
          kindLabel: '启动私服模式',
          gameId: 'hsr',
          detail: '已启动',
          result: 'ok',
          resultLabel: '成功',
          createdAt: '2026-12-01T19:00:00Z',
        },
      ],
    })
    renderDash()
    // 逐字段断言，任何一项读成 undefined 都会红
    expect(await screen.findByText('已启动')).toBeTruthy()
    expect(screen.getByText('启动私服模式')).toBeTruthy()
    expect(screen.getByText('成功')).toBeTruthy()
    expect(screen.getByText('2026-12-01 19:00')).toBeTruthy()
    expect(screen.queryByText(/undefined/)).toBeNull()
    expect(screen.queryByText('还没有活动记录')).toBeNull()
  })

  it('活动服务未就绪时仍给空态 + 原因', async () => {
    activityFn.mockResolvedValue({ State: 'unavailable', Value: null, Message: '活动服务尚未就绪' })
    renderDash()
    expect(await screen.findByText('还没有活动记录')).toBeTruthy()
    expect(screen.getByText('活动服务尚未就绪')).toBeTruthy()
  })
})

describe('素材降级', () => {
  it('后端未就绪时素材显示占位与原因，页面其余部分照常', async () => {
    renderDash()
    // Hero 与「素材」面板各一处，文案两处出现即可
    expect((await screen.findAllByText(/素材服务尚未就绪/)).length).toBeGreaterThan(0)
    // 关键内容不因素材缺失而消失
    expect(screen.getByRole('button', { name: '启动私服' })).toBeTruthy()
    expect(screen.getByText('打开日志目录')).toBeTruthy()
  })

  it('绑定缺失时也不抛错', async () => {
    const saved = (api as Record<string, unknown>).artwork
    delete (api as Record<string, unknown>).artwork
    renderDash()
    expect(screen.getByRole('heading', { name: '崩坏：星穹铁道' })).toBeTruthy()
    ;(api as Record<string, unknown>).artwork = saved
  })
})

describe('快捷操作', () => {
  it('打开日志目录调用 openFolder 并显示返回文案', async () => {
    ;(api.openFolder as unknown as ReturnType<typeof vi.fn>).mockResolvedValue('已打开日志目录')
    renderDash()
    await fireEvent.click(screen.getByRole('button', { name: '打开日志目录' }))
    expect(api.openFolder).toHaveBeenCalledWith('logs')
    expect(await screen.findByText('已打开日志目录')).toBeTruthy()
  })

  it('检查更新把上游版本显示出来', async () => {
    ;(api.checkUpdate as unknown as ReturnType<typeof vi.fn>).mockResolvedValue({
      error: '',
      available: true,
      latest: '0.9.6',
      current: '0.9.5',
      url: '',
      checkedAt: '',
      channel: 'release',
      notes: '',
    })
    renderDash()
    await fireEvent.click(screen.getByRole('button', { name: '检查更新' }))
    expect(await screen.findByText('发现新版本 0.9.6（当前 0.9.5）')).toBeTruthy()
  })
})

describe('Home 功能对照（不得丢）', () => {
  it('会话日志区存在，空日志给引导文案', async () => {
    renderDash()
    expect(await screen.findByText(/暂无会话日志/)).toBeTruthy()
  })

  it('三块环境信息都在：客户端 / 服务端 / 运行状态', async () => {
    renderDash()
    expect(screen.getByText('客户端')).toBeTruthy()
    // 「服务端」既是面板标题也是运行状态里的行标签
    expect(screen.getAllByText('服务端').length).toBeGreaterThan(0)
    expect(screen.getByText('运行状态')).toBeTruthy()
    // 端口必须同时给出**配置值**与**实际监听状态**：
    // 配置里写了端口不等于服务在听，只显示配置值会把"没起来"说成正常。
    expect(screen.getByText(/HTTP\s*端口/)).toBeTruthy()
    expect(screen.getByText(/UDP\s*端口/)).toBeTruthy()
    expect(screen.getByText('443', { exact: false })).toBeTruthy()
    expect(screen.getByText('23301', { exact: false })).toBeTruthy()
    expect(screen.getAllByText('未监听').length).toBe(2)
  })

  it('配置缺失时说明「未配置」而不是显示 0', async () => {
    renderDash({
      state: baseState({
        declared: '',
        server: { path: '', version: '', ready: true, note: '' },
        ports: {
          httpPort: 0,
          gamePort: 0,
          httpOpen: false,
          gameOpen: false,
          mismatch: false,
          mismatchMsg: '',
          httpOwner: 0,
          gameOwner: 0,
          ownerMsg: '',
        },
      }),
    })
    expect(screen.getByText('版本未知')).toBeTruthy()
    expect(screen.getByText('路径未配置')).toBeTruthy()
    // 端口为 0 时必须说「未配置」，不能把 0 当成一个端口号显示出来
    expect(screen.getAllByText('未配置').length).toBeGreaterThanOrEqual(2)
    expect(screen.queryByText('0', { exact: true })).toBeNull()
  })

  it('从未检查过时不显示假日期，而是「尚未检查更新」', async () => {
    // Go 的 time.Time 零值序列化成 0001-01-01T00:00:00Z，不是空串。
    // 直接展示会变成"上次检查 0001-01-01 00:00"，把没检查过说成一个具体时间。
    renderDash({
      state: baseState({
        update: {
          checkedAt: '0001-01-01T00:00:00Z',
          channel: '',
          current: '0.9.5',
          latest: '',
          available: false,
          url: '',
          notes: '',
          error: '',
        },
      }),
    })
    expect(screen.getByText('尚未检查更新')).toBeTruthy()
    expect(screen.queryByText(/0001-01-01/)).toBeNull()
  })

  it('检查过时显示检查时间', async () => {
    renderDash({
      state: baseState({
        update: {
          checkedAt: '2026-12-01T10:24:00Z',
          channel: 'release',
          current: '0.9.5',
          latest: '0.9.5',
          available: false,
          url: '',
          notes: '',
          error: '',
        },
      }),
    })
    expect(screen.getByText(/上次检查 2026-12-01 10:24/)).toBeTruthy()
  })

  it('运行中显示 PID', async () => {
    renderDash({
      state: baseState({
        running: {
          game: true,
          server: true,
          session: true,
          gamePid: 4242,
          srvPid: 99,
          sessionMode: 'private',
          sessionPhase: 'running',
          sessionPid: 4242,
          sessionMsg: '注入完成',
        },
      }),
    })
    // 会话条与运行状态各出现一次
    expect(screen.getAllByText('PID 4242').length).toBeGreaterThan(0)
    expect(screen.getByText('PID 99')).toBeTruthy()
    expect(screen.getByText('注入完成')).toBeTruthy()
  })
})
