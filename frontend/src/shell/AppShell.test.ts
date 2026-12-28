import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'

// 外壳理论上不碰后端；这里仍然整体替换绑定，
// 这样"切换游戏不得触发启动/停止"一旦被违反，测试会直接炸出来。
vi.mock('../lib/api', () => ({
  api: {
    snapshot: vi.fn(),
    games: vi.fn(),
    features: vi.fn(),
    startPrivate: vi.fn(),
    startOfficial: vi.fn(),
    stopServer: vi.fn(),
    serverUse: vi.fn(),
  },
  errText: (e: unknown) => String(e),
}))

import { api } from '../lib/api'
import type { GameEntry } from '../lib/view'
import { visibleNavFor } from '../lib/nav'
import ShellHost from './ShellHost.svelte'

afterEach(cleanup)

const GAMES: GameEntry[] = [
  {
    id: 'hsr',
    name: '崩坏：星穹铁道',
    capabilities: ['mod-injection'],
    missingCapabilities: [],
    installs: { state: 'ok', value: [] },
  },
  {
    id: 'gi',
    name: '原神',
    capabilities: [],
    missingCapabilities: ['mod-injection'],
    installs: { state: 'ok', value: [] },
  },
]

const FULL_CAPS = ['profile', 'mod-injection', 'external-server']

function hostProps(overrides: Record<string, unknown> = {}) {
  return {
    navGroups: visibleNavFor(FULL_CAPS),
    activeRoute: 'dashboard',
    title: '总览',
    games: GAMES,
    activeGameId: 'hsr',
    ...overrides,
  }
}

describe('AppShell 布局', () => {
  it('顶部导航按全局/游戏两组渲染8 个入口', () => {
    render(ShellHost, { props: hostProps() })
    const buttons = screen.getAllByRole('button')
    // 8 个导航项 + 1 个游戏切换器 + 1 个顶栏插槽按钮
    expect(buttons).toHaveLength(10)
    expect(screen.getByRole('group', { name: '全局' })).toBeTruthy()
    expect(screen.getByRole('group', { name: '游戏' })).toBeTruthy()
    expect(screen.getByText('游戏库')).toBeTruthy()
    expect(screen.getByText('MOD')).toBeTruthy()
  })

  it('顶栏渲染当前页标题与右侧插槽', () => {
    const { container } = render(ShellHost, { props: hostProps() })
    expect(container.querySelector('.topbar .title')?.textContent).toBe('总览')
    // 插槽被转发到顶栏右侧
    expect(screen.getByRole('button', { name: '搜索' })).toBeTruthy()
    expect(screen.getByText('内容区')).toBeTruthy()
  })

  it('当前项高亮（aria-current），其余不高亮', () => {
    const { container } = render(ShellHost, { props: hostProps({ activeRoute: 'mods' }) })
    const current = container.querySelectorAll('[aria-current="page"]')
    expect(current).toHaveLength(1)
    expect(current[0].textContent).toContain('MOD')
  })

  it('两组分区与矩阵一致：全局 5、游戏 4', () => {
    const { global, game } = visibleNavFor(FULL_CAPS)
    expect(global).toHaveLength(5)
    expect(game).toHaveLength(4)
  })
})

describe('AppShell 导航', () => {
  it('点击导航项带上所属工作区', async () => {
    const onNavigate = vi.fn()
    render(ShellHost, { props: hostProps({ onNavigate }) })

    await fireEvent.click(screen.getByRole('button', { name: '资源中心' }))
    expect(onNavigate).toHaveBeenCalledWith('global', 'resources')

    await fireEvent.click(screen.getByRole('button', { name: '服务端' }))
    expect(onNavigate).toHaveBeenCalledWith('game', 'server')
  })
})

describe('切换游戏不产生任何副作用', () => {
  it('只调用 onSwitchGame，且不调用任何启动/停止接口', async () => {
    const onSwitchGame = vi.fn()
    render(ShellHost, { props: hostProps({ onSwitchGame }) })

    // 打开切换器
    await fireEvent.click(screen.getByRole('button', { name: '崩坏：星穹铁道' }))
    // 选中另一个游戏
    await fireEvent.click(screen.getByRole('button', { name: /原神/ }))

    expect(onSwitchGame).toHaveBeenCalledTimes(1)
    expect(onSwitchGame).toHaveBeenCalledWith('gi')

    // 任务书 §4 硬要求：切换不得启动或停止任何东西
    expect(api.startPrivate).not.toHaveBeenCalled()
    expect(api.startOfficial).not.toHaveBeenCalled()
    expect(api.stopServer).not.toHaveBeenCalled()
    expect(api.serverUse).not.toHaveBeenCalled()
  })

  it('点击当前游戏不重复切换', async () => {
    const onSwitchGame = vi.fn()
    render(ShellHost, { props: hostProps({ onSwitchGame }) })

    await fireEvent.click(screen.getByRole('button', { name: '崩坏：星穹铁道' }))
    await fireEvent.click(screen.getByRole('button', { name: /崩坏：星穹铁道 hsr/ }))
    expect(onSwitchGame).not.toHaveBeenCalled()
  })
})
