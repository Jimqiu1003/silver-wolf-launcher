import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// App 是装配层：外壳 + 导航两轴 + 工作区状态 + 现有页面。
// 这里整体替换绑定，只验证"哪条路由渲染哪个页面"以及"切换游戏没有副作用"。

vi.mock('./lib/api', () => ({
  api: {
    snapshot: vi.fn(),
    browse: vi.fn(),
    downloads: vi.fn(),
    pauseDownload: vi.fn(),
    games: vi.fn(),
    features: vi.fn(),
    sessionLog: vi.fn(),
    proxyLog: vi.fn(),
    discoverSettings: vi.fn(),
    sessionReviews: vi.fn(),
    serverUse: vi.fn(),
    openFolder: vi.fn(),
    saveSettings: vi.fn(),
    checkUpdate: vi.fn(),
    checkComponents: vi.fn(),
    components: vi.fn(),
    packages: vi.fn(),
    downloadUpdate: vi.fn(),
    applyUpdate: vi.fn(),
    rollbackUpdate: vi.fn(),
    startPrivate: vi.fn(),
    startOfficial: vi.fn(),
    stopServer: vi.fn(),
    artwork: vi.fn(),
    activity: vi.fn(),
  },
  errText: (e: unknown) => String(e),
}))

import App from './App.svelte'
import { api } from './lib/api'
import type { GameEntry } from './lib/view'

afterEach(cleanup)

const GAMES: GameEntry[] = [
  {
    id: 'hsr',
    name: '崩坏：星穹铁道',
    capabilities: ['private-server', 'profile', 'mod-injection', 'external-server', 'game-settings', 'network-hook'],
    missingCapabilities: [],
    installs: { state: 'ok', value: [] },
  },
  {
    id: 'gi',
    name: '原神',
    capabilities: [],
    missingCapabilities: ['profile', 'mod-injection', 'external-server'],
    installs: { state: 'ok', value: [] },
  },
]

function baseState(over: Record<string, unknown> = {}) {
  return {
    version: '0.9.5',
    client: { path: '', version: '', ready: true, note: '' },
    server: { path: '', version: '', ready: true, note: '' },
    declared: '',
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
    net: {
      notes: [],
      tunnelUp: false,
      proxyOn: false,
      proxyAddr: '',
      loopbackOnly: true,
      loopbackMsg: '',
    },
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
    serverRun: {
      running: false,
      pid: 0,
      exe: '',
      dir: '',
      version: '',
      mismatch: false,
      message: '',
    },
    components: [],
    update: {
      checkedAt: '',
      channel: '',
      current: '0.9.5',
      latest: '',
      available: false,
      url: '',
      notes: '',
      error: '',
    },
    updateTrustConfigured: true,
    canRollback: true,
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
  }
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(api.snapshot).mockResolvedValue(baseState() as never)
  vi.mocked(api.games).mockResolvedValue({ state: 'ok', value: GAMES } as never)
  vi.mocked(api.downloads).mockResolvedValue({ state: 'ok', value: { active: 0, queued: 0, tasks: [] } })
  vi.mocked(api.features).mockResolvedValue({ state: 'ok', value: [] } as never)
  vi.mocked(api.sessionLog).mockResolvedValue('' as never)
  vi.mocked(api.proxyLog).mockResolvedValue([] as never)
  vi.mocked(api.sessionReviews).mockResolvedValue([])
  vi.mocked(api.checkUpdate).mockResolvedValue({ error: '' } as never)
  vi.mocked(api.checkComponents).mockResolvedValue([] as never)
  // P4：组件页首屏读快路径（不联网）。这里给一行真实结构，
  // 让 App 的路由断言能认出"确实渲染了组件页"而不是占位块。
  vi.mocked(api.components).mockResolvedValue({
    state: 'ok',
    value: [
      {
        id: 'launcher',
        name: 'Silver Wolf Launcher',
        kind: 'self',
        source: 'github:Jimqiu1003/silver-wolf-launcher',
        check: 'release',
        localVersion: '0.9.5',
        localPath: '',
        status: 'ok',
        message: '',
        note: '',
        latestVersion: '',
        latestUrl: '',
      },
    ],
    message: '',
  } as never)
  // P3 新增绑定：默认按"后端未就绪"返回，页面必须能降级
  vi.mocked(api.artwork).mockResolvedValue({
    State: 'unavailable',
    Message: '素材服务尚未就绪',
    Value: null,
  } as never)
  vi.mocked(api.activity).mockResolvedValue({
    State: 'unavailable',
    Message: '还没有操作记录',
    Value: null,
  } as never)
})

// 总览用封面游戏名作一级标题，其他工作区由统一顶栏提供。
function topTitle(): string {
  return document.querySelector('.topbar .title')?.textContent ?? ''
}

async function mountApp() {
  const result = render(App)
  // 等首帧快照落地：加载态消失即说明装配完成
  await waitFor(() => expect(screen.queryByText('正在读取状态')).toBeNull())
  return result
}

describe('外壳接管导航', () => {
  it('顶部导航先显示游戏页，再显示全局工具，各入口唯一', async () => {
    await mountApp()
    expect(topTitle()).toBe('总览')
    const nav = screen.getByRole('navigation', { name: '主导航' })
    expect(within(nav).getAllByRole('button').map((button) => button.textContent?.trim())).toEqual([
      '总览', 'MOD', '服务端', '配置', '游戏库', '活动', '资源中心', '设置',
    ])
  })

  it('从总览切换工作区始终只显示一个一级标题，MOD 显示对应的组件', async () => {
    await mountApp()
    const nav = screen.getByRole('navigation', { name: '主导航' })
    for (const [label, title] of [['总览', '崩坏：星穹铁道'], ['MOD', 'MOD 管理'], ['设置', '设置'], ['活动', '活动']]) {
      await fireEvent.click(within(nav).getByRole('button', { name: label }))
      await screen.findByRole('heading', { name: title, level: 1 })
      expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
      if (label === 'MOD') expect(document.querySelector('.topbar .subtitle')?.textContent).toBe('崩坏：星穹铁道 · SRMI')
    }
  })

  it('缺省就绪度（features 返回空表）不隐藏任何入口', async () => {
    await mountApp()
    // 矩阵里标了 NI 的活动页仍然在（后端还没上线就绪度绑定，不能误藏）
    expect(screen.getByRole('button', { name: '活动' })).toBeTruthy()
  })
})

describe('现有页面继续渲染', () => {
  // P3：dashboard 从"复用 Home"换成独立的 Dashboard。
  // 这是本次唯一改动的路由映射（Home.svelte 保留为回归参照，未删除）。
  it('dashboard → Dashboard', async () => {
    await mountApp()
    expect(screen.getByText('当前游戏')).toBeTruthy()
    expect(screen.getByRole('heading', { name: '崩坏：星穹铁道' })).toBeTruthy()
    // Home 的关键功能必须还在：启动、停止、会话日志
    expect(screen.getByRole('button', { name: '启动私服' })).toBeTruthy()
    expect(screen.getByRole('button', { name: '官方客户端' })).toBeTruthy()
    expect(screen.getByRole('button', { name: '停止服务端' })).toBeTruthy()
    expect(screen.queryByText('会话日志')).toBeNull()
  })

  // P3：library 从占位换成真正的游戏库
  it('library → Library（卡片网格）', async () => {
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: '游戏库' }))
    expect(await screen.findByRole('heading', { name: '游戏库' })).toBeTruthy()
    expect(await screen.findByText('原神')).toBeTruthy()
    expect(topTitle()).toBe('游戏库')
  })

  it('资源中心分别渲染组件与包', async () => {
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: '资源中心' }))
    expect(await screen.findByText('Silver Wolf Launcher')).toBeTruthy()
    expect(topTitle()).toBe('资源中心')
    await fireEvent.click(screen.getByRole('button', { name: '包' }))
    expect(await screen.findByRole('heading', { name: '包' })).toBeTruthy()
    expect(screen.queryByRole('heading', { name: '组件' })).toBeNull()
  })

  it('资源中心独立遵守组件与包的就绪度', async () => {
    vi.mocked(api.features).mockResolvedValue({ state: 'ok', value: [{ feature: 'components', readiness: 'not-implemented' }] })
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: '资源中心' }))
    expect(screen.queryByRole('button', { name: '组件' })).toBeNull()
    expect(await screen.findByRole('heading', { name: '包' })).toBeTruthy()
  })

  it('对照摘要使用上次会话的环境，不能随当前代理开关改变', async () => {
    const connection = { sampled: true, proxyOn: true, proxyObserved: true, reused: true,
      checkedAt: '2026-12-12T22:45:00+08:00', stage: 'delayed', confirmed: false, message: '未观察到分发' }
    vi.mocked(api.snapshot).mockResolvedValue(baseState({
      running: { ...baseState().running, connection },
    }) as never)
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: '设置' }))
    await fireEvent.click(screen.getByRole('button', { name: '高级 · 诊断' }))
    const input = await screen.findByLabelText(/对照摘要/) as HTMLInputElement
    expect(input.value).toBe('2026-12-12T22:45:00+08:00 · 复用服务端 · 系统代理开 · 观察到代理连接 · delayed · 握手未确认')
    expect(input.readOnly).toBe(true)
  })

  it('首次配置先补全草稿，不改手填路径或自动落盘', async () => {
    vi.mocked(api.snapshot).mockResolvedValue(baseState({ firstRun: true }) as never)
    vi.mocked(api.discoverSettings).mockResolvedValue({ ...baseState().config, gamePath: 'C:/Auto', serverPath: 'D:/Server', httpPort: 21555 })
    await mountApp()
    await fireEvent.click(await screen.findByRole('button', { name: '开始配置' }))
    const client = await screen.findByLabelText('客户端目录')
    await fireEvent.input(client, { target: { value: 'D:/Mine' } })
    await fireEvent.click(screen.getByRole('button', { name: '查找本地资源' }))
    expect(await screen.findByDisplayValue('D:/Server')).toBeTruthy()
    expect(screen.getByDisplayValue('D:/Mine')).toBeTruthy()
    expect(screen.getByDisplayValue('21555')).toBeTruthy()
    expect(api.saveSettings).not.toHaveBeenCalled()
  })

  it('设置区分应用和当前游戏，诊断集中会话与网络日志', async () => {
    vi.mocked(api.sessionReviews).mockResolvedValue([{ time: '2026-12-12 23:12:08', stage: 'delayed' }])
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: '设置' }))
    expect(screen.getByRole('heading', { name: '应用设置' })).toBeTruthy()
    expect(screen.getByRole('heading', { name: '当前游戏设置' })).toBeTruthy()
    expect(screen.queryByText('最近请求')).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: '高级 · 诊断' }))
    expect(await screen.findByText(/暂无会话日志/)).toBeTruthy()
    expect(screen.getByText('最近请求')).toBeTruthy()
    expect(await screen.findByText('未确认分发')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: '打开日志目录' }))
    expect(api.openFolder).toHaveBeenCalledWith('logs')
    await fireEvent.click(screen.getByRole('button', { name: '活动' }))
    expect(await screen.findByRole('heading', { name: '活动' })).toBeTruthy()
    expect(screen.queryByText('会话日志')).toBeNull()
  })

  it('server → Servers（保留服务端版本与运行配置）', async () => {
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: '服务端' }))
    expect(await screen.findByText('当前运行配置')).toBeTruthy()
  })
})

describe('顶栏入口', () => {
  it('任务角标、抽屉操作与完整任务中心共享下载队列', async () => {
    vi.mocked(api.downloads).mockResolvedValue({ state: 'ok', value: { active: 1, queued: 0, tasks: [{
      id: 'task-1', assetName: 'bundle.zip', state: 'running', stateLabel: '下载中', receivedBytes: 20,
      percent: { state: 'ok', value: 20 }, speedLabel: '', verifyLabel: '', error: '',
    }] } })
    await mountApp()
    const trigger = screen.getByRole('button', { name: '下载任务' })
    expect(within(trigger).getByText('1')).toBeTruthy()
    await fireEvent.click(trigger)
    const drawer = screen.getByRole('complementary', { name: '下载任务' })
    expect(within(drawer).getByText('bundle.zip')).toBeTruthy()
    await fireEvent.click(within(drawer).getByRole('button', { name: '暂停' }))
    expect(api.pauseDownload).toHaveBeenCalledWith('task-1')
    await fireEvent.click(within(drawer).getByRole('button', { name: '打开任务中心' }))
    expect(screen.getByRole('heading', { name: '任务中心' })).toBeTruthy()
    expect(screen.getByText('bundle.zip')).toBeTruthy()
    expect(screen.queryByRole('complementary', { name: '下载任务' })).toBeNull()
  })

  it('下载后端以 unavailable 表示空队列，抽屉显示空态及零计数', async () => {
    vi.mocked(api.downloads).mockResolvedValue({
      state: 'unavailable', message: '还没有下载任务', value: { active: 0, queued: 0, tasks: [] },
    })
    await mountApp()
    const trigger = screen.getByRole('button', { name: '下载任务' })
    expect(within(trigger).getByText('0')).toBeTruthy()
    await fireEvent.click(trigger)
    expect(screen.getByText('没有待处理的下载任务')).toBeTruthy()
    await fireEvent.keyDown(window, { key: 'Escape' })
    expect(document.activeElement).toBe(trigger)
  })

  it('顶部更新角标打开自更新面板', async () => {
    vi.mocked(api.snapshot).mockResolvedValue(baseState({
      update: { available: true, current: '0.9.7', latest: '0.9.8' },
    }) as never)
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: '更新，有新版本' }))
    expect(screen.getByRole('heading', { name: '启动器更新' })).toBeTruthy()
    expect(screen.getByRole('button', { name: '回退上一版' })).toBeTruthy()
    expect(api.checkUpdate).not.toHaveBeenCalled()
  })
})

describe('游戏页面', () => {
  it('mods 已有真实页面，不再是占位', async () => {
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: 'MOD' }))
    // P4 起 MOD 页有真实内容：读不到列表时必须说"读不到"，不能落成空列表
    expect(await screen.findByRole('heading', { name: 'MOD 管理' })).toBeTruthy()
    expect(screen.queryByText(/将在 P3 实现/)).toBeNull()
  })

  it('profiles 已有真实页面，不再是占位', async () => {
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: '配置' }))
    expect(await screen.findByRole('heading', { name: '配置档' })).toBeTruthy()
    expect(screen.queryByText(/将在 P3 实现/)).toBeNull()
  })
})

describe('后端结构的两种命名都要认', () => {
  // uiview 的结构体没有 json tag（导出名大写），internal/app.State 有 tag（小写）。
  // 少了这层兼容，真实 WebView 里游戏列表会被判成"读不到"。
  it('Go 导出字段名（大写）也能解析出游戏与能力', async () => {
    vi.mocked(api.games).mockResolvedValue({
      State: 'ok',
      Message: '',
      Value: [
        {
          ID: 'hsr',
          Name: '崩坏：星穹铁道',
          Capabilities: ['profile', 'mod-injection', 'external-server'],
          MissingCapabilities: [],
          Installs: { State: 'ok', Value: [] },
        },
      ],
    } as never)

    await mountApp()
    expect(screen.getByRole('heading', { name: '崩坏：星穹铁道' })).toBeTruthy()
    // 能力解析成功才会出现 MOD 入口
    expect(screen.getByRole('button', { name: 'MOD' })).toBeTruthy()
  })
})

describe('切换游戏', () => {
  it('只换当前游戏，不调用任何启动/停止接口', async () => {
    await mountApp()

    await fireEvent.click(screen.getByRole('button', { name: '崩坏：星穹铁道' }))
    await fireEvent.click(screen.getByRole('button', { name: /原神/ }))

    expect(api.startPrivate).not.toHaveBeenCalled()
    expect(api.startOfficial).not.toHaveBeenCalled()
    expect(api.stopServer).not.toHaveBeenCalled()
    expect(api.serverUse).not.toHaveBeenCalled()

    // 原神没有声明任何游戏能力 → MOD 入口消失，且当前页回落到总览
    await waitFor(() => expect(screen.queryByRole('button', { name: 'MOD' })).toBeNull())
    expect(topTitle()).toBe('总览')
    expect(screen.queryByRole('button', { name: '服务端' })).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: '设置' }))
    expect(screen.queryByRole('heading', { name: '当前游戏设置' })).toBeNull()
    expect(screen.getByRole('heading', { name: '应用设置' })).toBeTruthy()
  })

  it('切回原游戏时回到它上次停留的页面', async () => {
    await mountApp()

    // hsr 上先切到服务端
    await fireEvent.click(screen.getByRole('button', { name: '服务端' }))
    await screen.findByText('当前运行配置')

    // 换到原神再换回来
    await fireEvent.click(screen.getByRole('button', { name: '崩坏：星穹铁道' }))
    await fireEvent.click(screen.getByRole('button', { name: /原神/ }))
    await waitFor(() => expect(topTitle()).toBe('总览'))

    await fireEvent.click(screen.getByRole('button', { name: '原神' }))
    await fireEvent.click(screen.getByRole('button', { name: /崩坏：星穹铁道 hsr/ }))
    // 回到 hsr 上次停留的服务端页
    expect(await screen.findByText('当前运行配置')).toBeTruthy()
  })
})

describe('快捷搜索和设置', () => {
  it('Ctrl+K 直达端口，且不会执行启动命令', async () => {
    await mountApp()
    await fireEvent.keyDown(window, { key: 'k', ctrlKey: true })
    const input = screen.getByRole('combobox')
    expect(document.activeElement).toBe(input)
    await fireEvent.input(input, { target: { value: 'UDP' } })
    await fireEvent.keyDown(input, { key: 'Enter' })
    expect(document.activeElement?.id).toBe('httpPort')
    expect(api.startPrivate).not.toHaveBeenCalled()
    expect(api.saveSettings).not.toHaveBeenCalled()
  })

  it('结果服从能力，Escape 恢复焦点', async () => {
    vi.mocked(api.games).mockResolvedValue({ state: 'ok', value: [GAMES[1]] })
    await mountApp()
    const trigger = screen.getByRole('button', { name: /搜索/ })
    await fireEvent.click(trigger)
    expect(screen.queryByRole('option', { name: /端口设置|服务端|MOD/ })).toBeNull()
    await fireEvent.keyDown(window, { key: 'Escape' })
    expect(screen.queryByRole('combobox')).toBeNull()
    expect(document.activeElement).toBe(trigger)
  })

  it('在设置分组和游戏之间切换时保留草稿，继续编辑会回到原游戏', async () => {
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: '设置' }))
    await fireEvent.click(screen.getByRole('button', { name: '路径与端口' }))
    const gamePath = screen.getByRole('textbox', { name: '客户端目录' })
    await fireEvent.input(gamePath, { target: { value: 'D:/MyClient' } })
    await fireEvent.click(screen.getByRole('button', { name: '启动器' }))
    expect(screen.queryByRole('textbox', { name: '客户端目录' })).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: '崩坏：星穹铁道' }))
    await fireEvent.click(screen.getByRole('button', { name: /原神/ }))
    await fireEvent.click(screen.getByRole('button', { name: '设置' }))
    expect(screen.queryByRole('button', { name: '路径与端口' })).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: /继续编辑/ }))
    expect(screen.getByRole('button', { name: '路径与端口' }).getAttribute('aria-pressed')).toBe('true')
    expect((screen.getByRole('textbox', { name: '客户端目录' }) as HTMLInputElement).value).toBe('D:/MyClient')
    expect(api.saveSettings).not.toHaveBeenCalled()
    expect(api.startPrivate).not.toHaveBeenCalled()
  })

  it('从失败项直达目录，浏览后切页保留草稿，配置变化时拒绝覆盖', async () => {
    const state = baseState()
    state.client.ready = false
    vi.mocked(api.snapshot).mockResolvedValue(state as never)
    vi.mocked(api.browse).mockResolvedValue('D:/Other')
    await mountApp()
    await fireEvent.click(screen.getByRole('button', { name: '检查客户端' }))
    expect(document.activeElement?.id).toBe('gamePath')
    await fireEvent.click(screen.getByRole('button', { name: '浏览客户端目录' }))
    await fireEvent.click(screen.getByRole('button', { name: '总览' }))
    vi.mocked(api.snapshot).mockRejectedValueOnce(new Error('snapshot lost'))
    await fireEvent.click(screen.getByText('刷新环境'))
    expect(await screen.findByText(/snapshot lost/)).toBeTruthy()
    vi.mocked(api.snapshot).mockResolvedValue(baseState({ config: { ...state.config, httpPort: 6010 } }) as never)
    await fireEvent.click(screen.getByText('重试'))
    await fireEvent.click(screen.getByText(/继续编辑/))
    expect((screen.getByLabelText('客户端目录') as HTMLInputElement).value).toBe('D:/Other')
    expect((screen.getByText('保存') as HTMLButtonElement).disabled).toBe(true)
    await fireEvent.click(screen.getByText('重新载入'))
    expect((screen.getByLabelText('客户端目录') as HTMLInputElement).value).toBe('')
    expect(api.saveSettings).not.toHaveBeenCalled()
  })
})
