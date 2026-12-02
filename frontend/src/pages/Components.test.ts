import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// 组件页会调用 Wails 绑定；这里整体替换掉，测试不发任何请求。
vi.mock('../lib/api', () => ({
  api: {
    components: vi.fn(),
    checkComponents: vi.fn(),
    checkUpdate: vi.fn(),
    downloadUpdate: vi.fn(),
    applyUpdate: vi.fn(),
    rollbackUpdate: vi.fn(),
  },
  errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import Components from './Components.svelte'
import { api } from '../lib/api'

const componentsFn = api.components as unknown as ReturnType<typeof vi.fn>
const checkComponentsFn = api.checkComponents as unknown as ReturnType<typeof vi.fn>
const downloadFn = api.downloadUpdate as unknown as ReturnType<typeof vi.fn>

afterEach(cleanup)

beforeEach(() => {
  componentsFn.mockReset()
  checkComponentsFn.mockReset()
  downloadFn.mockReset()
})

// baseState 造一份够渲染的最小快照；只填页面真正读到的字段。
function baseState(overrides: Record<string, any> = {}) {
  return {
    version: '0.9.0',
    components: [],
    update: {
      checkedAt: '',
      current: '0.9.0',
      latest: '',
      available: false,
      url: '',
      notes: '',
      error: '',
      channel: '',
    },
    updateTrustConfigured: true,
    running: {
      session: false,
      sessionPhase: '',
      sessionMode: '',
      sessionPid: 0,
      sessionMsg: '',
      game: false,
      server: false,
      srvPid: 0,
    },
    ...overrides,
  } as any
}

function comp(over: Record<string, unknown>) {
  return {
    id: 'x',
    name: 'X',
    kind: 'external',
    source: '',
    check: 'release',
    localVersion: '',
    localPath: '',
    status: 'ok',
    message: '',
    note: '',
    latestVersion: '',
    latestUrl: '',
    ...over,
  }
}

const OK_VIEW = {
  state: 'ok',
  value: [
    comp({
      id: 'launcher',
      name: 'Silver Wolf Launcher',
      kind: 'self',
      localVersion: '0.9.0',
      note: '本程序',
      latestVersion: '',
    }),
    comp({
      id: 'srmi',
      name: 'SRMI / 3DMigoto',
      localVersion: '1.3.3.0',
      localPath: 'D:\\06_Game-Lab\\XXMI-Launcher\\SRMI\\d3d11.dll',
      status: 'ok',
      latestVersion: '2.5.0',
      latestUrl: 'https://example.invalid/srmi',
    }),
    comp({
      id: 'server',
      name: 'March7thHoney',
      status: 'missing',
      message: '文件不存在：D:\\server\\March7thHoney.exe',
    }),
  ],
  message: '',
}

function mount(props: Record<string, unknown> = {}) {
  return render(Components, { props: { state: baseState(), ...props } })
}

function button(label: RegExp | string): HTMLButtonElement {
  const els = screen.getAllByRole('button', { name: label })
  return els[0] as HTMLButtonElement
}

describe('首屏只读快路径（不联网）', () => {
  it('挂载时只调 api.components，不调 checkComponents', async () => {
    componentsFn.mockResolvedValue(OK_VIEW)
    mount()

    await waitFor(() => expect(componentsFn).toHaveBeenCalledTimes(1))
    // 这条是本页最重要的断言：CheckComponents 带 25 秒超时，
    // 出现在首屏路径上等于每次进页面都可能卡 25 秒。
    expect(checkComponentsFn).not.toHaveBeenCalled()
  })

  it('点「检查组件更新」才发起慢检查，完成后重读快路径', async () => {
    componentsFn.mockResolvedValue(OK_VIEW)
    checkComponentsFn.mockResolvedValue(OK_VIEW.value)
    mount()

    await waitFor(() => expect(componentsFn).toHaveBeenCalledTimes(1))
    await fireEvent.click(button(/检查组件更新/))

    await waitFor(() => expect(checkComponentsFn).toHaveBeenCalledTimes(1))
    // 检查结果进了后端缓存，页面重读一次快路径把它显示出来
    await waitFor(() => expect(componentsFn).toHaveBeenCalledTimes(2))
    expect(screen.getByText(/已检查 3 个组件的上游发布/)).toBeTruthy()
  })
})

describe('ok：分组与条目', () => {
  it('按 kind 分组并显示每组条目数', async () => {
    componentsFn.mockResolvedValue(OK_VIEW)
    const { container } = mount()

    await waitFor(() => expect(screen.getByText('SRMI / 3DMigoto')).toBeTruthy())

    const self = container.querySelector('[data-group="self"]') as HTMLElement
    const external = container.querySelector('[data-group="external"]') as HTMLElement
    expect(self).toBeTruthy()
    expect(external).toBeTruthy()

    // 组头 = 中文组名 + 条目数（数量必须写在组头上，不是让用户自己数）
    expect(self.textContent).toContain('本程序')
    expect(self.textContent).toContain('1 项')
    expect(external.textContent).toContain('外部程序')
    expect(external.textContent).toContain('2 项')
  })

  it('每行显示名称、本地版本、路径与状态文字', async () => {
    componentsFn.mockResolvedValue(OK_VIEW)
    mount()

    await waitFor(() => expect(screen.getByText('SRMI / 3DMigoto')).toBeTruthy())
    expect(screen.getByText('1.3.3.0')).toBeTruthy()
    expect(screen.getByText(/d3d11\.dll/)).toBeTruthy()

    // 状态必须是文字，不能只靠颜色（色弱用户看不出橙点红点）
    expect(screen.getAllByText('正常').length).toBeGreaterThan(0)
    expect(screen.getByText('缺失')).toBeTruthy()
    // 缺失行要给出原因
    expect(screen.getByText(/文件不存在/)).toBeTruthy()
  })

  it('长路径默认截断，可展开看全文', async () => {
    componentsFn.mockResolvedValue(OK_VIEW)
    mount()

    const pathBtn = await screen.findByTitle(/d3d11\.dll/)
    expect(pathBtn.getAttribute('aria-expanded')).toBe('false')
    await fireEvent.click(pathBtn)
    expect(pathBtn.getAttribute('aria-expanded')).toBe('true')
  })
})

describe('latestVersion 为空是正常状态', () => {
  it('没检查过上游时显示「未检查」，而不是错误', async () => {
    componentsFn.mockResolvedValue({
      state: 'ok',
      value: [comp({ id: 'launcher', name: 'Silver Wolf Launcher', kind: 'self', localVersion: '0.9.0' })],
      message: '',
    })
    mount()

    await waitFor(() => expect(screen.getByText('未检查')).toBeTruthy())
    expect(screen.queryByText(/未知错误/)).toBeNull()
    expect(screen.queryByText('读取组件状态失败')).toBeNull()
  })

  it('有上游版本时显示版本号与发布链接', async () => {
    componentsFn.mockResolvedValue(OK_VIEW)
    mount()

    const link = await screen.findByRole('link', { name: '2.5.0' })
    expect(link.getAttribute('href')).toBe('https://example.invalid/srmi')
  })
})

describe('四态：读不到不等于没有', () => {
  it('unavailable 显示不可用与下一步，不渲染空列表', async () => {
    componentsFn.mockResolvedValue({
      state: 'unavailable',
      value: [],
      message: '没有识别到任何组件；请先在「设置」中指定 XXMI / SRMI 位置',
    })
    mount()

    await waitFor(() => expect(screen.getByText('组件信息当前不可用')).toBeTruthy())
    expect(screen.getByText(/请先在「设置」中指定/)).toBeTruthy()
    // 关键：不能把"读不到"渲染成"没有组件"
    expect(screen.queryByText('没有任何组件')).toBeNull()
  })

  it('error 显示原因原文', async () => {
    componentsFn.mockResolvedValue({
      state: 'error',
      value: [],
      message: '读取配置失败: 配置文件不是合法 JSON',
    })
    mount()

    await waitFor(() => expect(screen.getByText('读取组件状态失败')).toBeTruthy())
    expect(screen.getByText(/配置文件不是合法 JSON/)).toBeTruthy()
  })

  it('绑定抛错也落到 error 态并带原文', async () => {
    componentsFn.mockRejectedValue(new Error('method not found'))
    mount()

    await waitFor(() => expect(screen.getByText('读取组件状态失败')).toBeTruthy())
    expect(screen.getByText(/method not found/)).toBeTruthy()
  })
})

describe('保留的自更新能力', () => {
  const available = {
    checkedAt: '',
    current: '0.9.0',
    latest: '0.9.1',
    available: true,
    url: '',
    notes: '',
    error: '',
    channel: 'release',
  }

  it('有可用更新时允许下载，但不允许应用（还没下载）', async () => {
    componentsFn.mockResolvedValue(OK_VIEW)
    mount({ state: baseState({ update: available }) })

    await waitFor(() => expect(screen.getByText('SRMI / 3DMigoto')).toBeTruthy())
    expect(button(/下载并校验/).disabled).toBe(false)
    expect(button(/应用并重启/).disabled).toBe(true)
  })

  it('会话运行中时下载、应用、回退全部禁用', async () => {
    componentsFn.mockResolvedValue(OK_VIEW)
    mount({
      state: baseState({
        update: available,
        running: {
          session: true,
          sessionPhase: 'running',
          sessionMode: 'private',
          sessionPid: 42,
          sessionMsg: '',
          game: true,
          server: true,
          srvPid: 9,
        },
      }),
    })

    await waitFor(() => expect(screen.getByText('SRMI / 3DMigoto')).toBeTruthy())
    expect(button(/下载并校验/).disabled).toBe(true)
    expect(button(/应用并重启/).disabled).toBe(true)
    expect(button(/回退上一版/).disabled).toBe(true)
  })

  it('下载动作显示 stage 与 message', async () => {
    componentsFn.mockResolvedValue(OK_VIEW)
    downloadFn.mockResolvedValue({ version: '0.9.1', stage: 'downloading', message: '正在下载 12.3 MB' })
    mount({ state: baseState({ update: available }) })

    await fireEvent.click(button(/下载并校验/))
    await waitFor(() => expect(screen.getByText(/downloading/)).toBeTruthy())
    expect(screen.getByText(/正在下载 12\.3 MB/)).toBeTruthy()
  })
})
