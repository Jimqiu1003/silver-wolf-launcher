import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// 游戏库：搜索、筛选、空态、卡片点击。
// 卡图依赖素材绑定，这里一律让它失败——库页在素材不可用时也必须完整可用。

vi.mock('../lib/api', () => ({
  api: { artwork: vi.fn() },
  errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import Library from './Library.svelte'
import { api } from '../lib/api'
import type { GameEntry } from '../lib/view'

const artworkFn = api.artwork as unknown as ReturnType<typeof vi.fn>

afterEach(cleanup)

beforeEach(() => {
  artworkFn.mockReset().mockRejectedValue(new Error('method not found'))
})

const HSR: GameEntry = {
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
        executable: 'StarRail.exe',
        version: { state: 'ok', value: '3.1.0' },
        valid: true,
      },
    ],
  },
}

const GI: GameEntry = {
  id: 'gi',
  name: '原神',
  capabilities: [],
  missingCapabilities: ['profile', 'mod-injection', 'external-server'],
  installs: { state: 'unavailable', value: [], message: '未检测到安装' },
}

const GAMES = [HSR, GI]

function renderLib(props: Record<string, unknown> = {}) {
  return render(Library, {
    props: { games: GAMES, loading: false, message: '', activeGameId: 'hsr', onSelect: vi.fn(), ...props },
  })
}

describe('卡片内容', () => {
  it('每个游戏一张卡：名称、安装状态、版本、能力标签', async () => {
    renderLib()

    // 筛选按钮也叫「已安装」，所以按卡片范围查询，避免歧义
    const hsr = screen.getByRole('button', { name: /崩坏：星穹铁道/ })
    const gi = screen.getByRole('button', { name: /原神/ })

    expect(within(hsr).getByText('已安装')).toBeTruthy()
    expect(within(gi).getByText('未安装')).toBeTruthy()

    expect(within(hsr).getByText('版本 3.1.0')).toBeTruthy()
    // 原神的版本读不到 → 明确写"版本未知"
    expect(within(gi).getByText('版本未知')).toBeTruthy()

    // 能力标签翻译成中文
    expect(within(hsr).getByText('配置档')).toBeTruthy()
    expect(within(hsr).getByText('MOD')).toBeTruthy()
    expect(within(hsr).getByText('外部服务端')).toBeTruthy()
    // 没有能力的游戏给出说明而不是留空
    expect(within(gi).getByText('该游戏未声明任何可插拔能力')).toBeTruthy()

    await waitFor(() => expect(artworkFn).toHaveBeenCalled())
  })

  it('素材不可用时卡片显示占位块，不影响其它信息', async () => {
    renderLib()
    // 两张卡的占位都带原因（同一文案出现多次）
    expect((await screen.findAllByText(/素材服务尚未就绪/)).length).toBeGreaterThan(0)
    expect(screen.getByText('崩坏：星穹铁道')).toBeTruthy()
  })
})

describe('搜索', () => {
  it('按名称过滤', async () => {
    renderLib()
    await fireEvent.input(screen.getByLabelText('搜索游戏'), { target: { value: '原' } })

    expect(screen.getByText('原神')).toBeTruthy()
    expect(screen.queryByText('崩坏：星穹铁道')).toBeNull()
  })

  it('按 id 也能搜（用户记得住 hsr 但记不住中文全名时）', async () => {
    renderLib()
    await fireEvent.input(screen.getByLabelText('搜索游戏'), { target: { value: 'gi' } })

    expect(screen.getByText('原神')).toBeTruthy()
    expect(screen.queryByText('崩坏：星穹铁道')).toBeNull()
  })

  it('搜不到时给空态与清除入口', async () => {
    renderLib()
    await fireEvent.input(screen.getByLabelText('搜索游戏'), { target: { value: 'zzz' } })

    expect(screen.getByText('没有匹配的游戏')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: '清除筛选' }))
    expect(screen.getByText('崩坏：星穹铁道')).toBeTruthy()
  })
})

describe('筛选', () => {
  it('已安装只剩装了的那一个', async () => {
    renderLib()
    await fireEvent.click(screen.getByRole('button', { name: '已安装' }))

    expect(screen.getByText('崩坏：星穹铁道')).toBeTruthy()
    expect(screen.queryByText('原神')).toBeNull()
  })

  it('未安装只剩没装的那一个', async () => {
    renderLib()
    await fireEvent.click(screen.getByRole('button', { name: '未安装' }))

    expect(screen.getByText('原神')).toBeTruthy()
    expect(screen.queryByText('崩坏：星穹铁道')).toBeNull()
  })

  it('筛选按钮有 aria-pressed 状态', async () => {
    renderLib()
    const all = screen.getByRole('button', { name: '全部' })
    expect(all.getAttribute('aria-pressed')).toBe('true')
    await fireEvent.click(screen.getByRole('button', { name: '未安装' }))
    expect(screen.getByRole('button', { name: '未安装' }).getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByRole('button', { name: '全部' }).getAttribute('aria-pressed')).toBe('false')
  })
})

describe('空态', () => {
  it('一个游戏都没有时给出添加引导，并说明注册未实现', async () => {
    renderLib({ games: [], activeGameId: null })
    expect(screen.getByText('还没有添加游戏')).toBeTruthy()
    expect(screen.getByText(/多游戏注册需要扩展注册表写入/)).toBeTruthy()
  })

  it('读不到游戏列表时说的是"读不到"而不是"没有游戏"', () => {
    renderLib({ games: null, message: '后端未连接' })
    expect(screen.getByText('读不到游戏列表')).toBeTruthy()
    expect(screen.getByText('后端未连接')).toBeTruthy()
    expect(screen.queryByText('还没有添加游戏')).toBeNull()
  })

  it('加载中显示加载态', () => {
    renderLib({ games: null, loading: true })
    expect(screen.getByText('正在读取游戏列表')).toBeTruthy()
  })

  it('「添加游戏」按钮展开 not-implemented 说明', async () => {
    renderLib()
    await fireEvent.click(screen.getByRole('button', { name: '添加游戏' }))
    expect(screen.getByText('多游戏注册尚未实现')).toBeTruthy()
  })
})

describe('选择游戏', () => {
  it('点卡片把该游戏 id 交给上层（由 App 切换并回到总览）', async () => {
    const onSelect = vi.fn()
    renderLib({ onSelect })

    await fireEvent.click(screen.getByText('原神'))
    expect(onSelect).toHaveBeenCalledWith('gi')
  })
})
