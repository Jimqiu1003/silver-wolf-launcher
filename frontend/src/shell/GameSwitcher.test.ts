import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import GameSwitcher from './GameSwitcher.svelte'
import type { GameEntry } from '../lib/view'

afterEach(cleanup)

function game(over: Partial<GameEntry> = {}): GameEntry {
  return {
    id: 'hsr',
    name: '崩坏：星穹铁道',
    capabilities: [],
    missingCapabilities: [],
    installs: { state: 'ok', value: [] },
    ...over,
  }
}

describe('GameSwitcher', () => {
  it('弹层列出所有游戏，并用首字块占位（不空白）', async () => {
    const { container } = render(GameSwitcher, {
      props: {
        games: [game(), game({ id: 'gi', name: '原神' })],
        activeGameId: 'hsr',
      },
    })

    await fireEvent.click(screen.getByRole('button', { name: '崩坏：星穹铁道' }))

    // 每个游戏都有首字块：崩 / 原（不依赖封面图）
    const badges = [...container.querySelectorAll('.card-badge')].map((el) => el.textContent)
    expect(badges).toEqual(['崩', '原'])
  })

  it('名字为空时首字回落到 ?，仍然有内容', async () => {
    const { container } = render(GameSwitcher, {
      props: { games: [game({ id: 'x', name: '   ' })], activeGameId: null },
    })
    await fireEvent.click(screen.getByRole('button', { name: '选择游戏' }))
    expect(container.querySelector('.card-badge')?.textContent).toBe('?')
  })

  it('选中游戏只调用 onSelect', async () => {
    const onSelect = vi.fn()
    render(GameSwitcher, {
      props: { games: [game(), game({ id: 'gi', name: '原神' })], activeGameId: 'hsr', onSelect },
    })

    await fireEvent.click(screen.getByRole('button', { name: '崩坏：星穹铁道' }))
    await fireEvent.click(screen.getByRole('button', { name: /原神/ }))

    expect(onSelect).toHaveBeenCalledWith('gi')
  })

  it('点击当前游戏不触发切换', async () => {
    const onSelect = vi.fn()
    render(GameSwitcher, { props: { games: [game()], activeGameId: 'hsr', onSelect } })

    await fireEvent.click(screen.getByRole('button', { name: '崩坏：星穹铁道' }))
    await fireEvent.click(screen.getByRole('button', { name: /崩坏：星穹铁道 hsr/ }))
    expect(onSelect).not.toHaveBeenCalled()
  })

  it('没有游戏时给空态，不出现空白弹层', async () => {
    render(GameSwitcher, { props: { games: [], activeGameId: null } })
    await fireEvent.click(screen.getByRole('button', { name: '没有游戏' }))
    expect(screen.getByText('还没有添加游戏')).toBeTruthy()
  })

  it('读不到游戏列表时展示后端原文', async () => {
    render(GameSwitcher, { props: { games: null, message: '快照读取失败' } })
    // 读不到 ≠ 没有游戏：触发器文案必须区分开
    await fireEvent.click(screen.getByRole('button', { name: '读不到游戏' }))
    expect(screen.getByText('读不到游戏列表')).toBeTruthy()
    expect(screen.getByText('快照读取失败')).toBeTruthy()
  })

  it('加载中给加载态', async () => {
    render(GameSwitcher, { props: { games: null, loading: true } })
    await fireEvent.click(screen.getByRole('button', { name: '正在读取游戏' }))
    expect(screen.getByText('正在读取游戏列表')).toBeTruthy()
  })

  it('遮罩点击关闭弹层', async () => {
    render(GameSwitcher, { props: { games: [game()], activeGameId: 'hsr' } })
    await fireEvent.click(screen.getByRole('button', { name: '崩坏：星穹铁道' }))
    expect(screen.getByText('切换游戏')).toBeTruthy()

    await fireEvent.click(screen.getByRole('button', { name: '关闭游戏列表' }))
    expect(screen.queryByText('切换游戏')).toBeNull()
  })
})
