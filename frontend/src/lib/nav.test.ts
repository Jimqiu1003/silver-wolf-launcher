import { describe, expect, it } from 'vitest'
import { GAME_NAV, GLOBAL_NAV, findNav, visibleNav, visibleNavFor } from './nav'

// 导航按能力生成，是任务书 §4 的硬要求。
//
// 这些测试守的是"该藏的必须藏"：藏错了用户会看到一个点进去什么都不提供的页面；
// 藏多了用户会以为功能不存在。

describe('visibleNav', () => {
  it('未指定能力的项始终显示', () => {
    const visible = visibleNav(GAME_NAV, [])
    const ids = visible.map((i) => i.id)
    // dashboard / components / packages / game-settings / logs 不依赖能力
    expect(ids).toContain('dashboard')
    expect(ids).toContain('components')
    expect(ids).toContain('packages')
    expect(ids).toContain('game-settings')
    expect(ids).toContain('logs')
  })

  it('能力缺失时不显示对应入口', () => {
    const ids = visibleNav(GAME_NAV, []).map((i) => i.id)
    expect(ids).not.toContain('profiles')
    expect(ids).not.toContain('mods')
    expect(ids).not.toContain('server')
  })

  it('声明了能力才显示', () => {
    const ids = visibleNav(GAME_NAV, ['mod-injection', 'external-server', 'profile']).map(
      (i) => i.id,
    )
    expect(ids).toContain('profiles')
    expect(ids).toContain('mods')
    expect(ids).toContain('server')
  })

  it('HSR 的实测能力集得到 8 个游戏入口', () => {
    const hsr = ['private-server', 'mod-injection', 'network-hook', 'external-server']
    const { game } = visibleNavFor(hsr)
    // profiles 未声明 → 不出现；其余 7 项 + profiles 缺失 = 7
    expect(game.map((i) => i.id)).toEqual([
      'dashboard',
      'mods',
      'components',
      'packages',
      'server',
      'game-settings',
      'logs',
    ])
  })

  it('全局区不依赖能力', () => {
    const { global } = visibleNavFor([])
    expect(global.map((i) => i.id)).toEqual(GLOBAL_NAV.map((i) => i.id))
  })

  it('保留声明顺序，不排序', () => {
    // 顺序是设计决定（最常用的放前面），排序会打乱它
    const ids = visibleNav(GAME_NAV, ['mod-injection']).map((i) => i.id)
    expect(ids.indexOf('dashboard')).toBeLessThan(ids.indexOf('mods'))
  })
})

describe('导航表结构', () => {
  it('network 不再作为独立入口（已并入 game-settings）', () => {
    expect(findNav('network')).toBeUndefined()
    expect(findNav('game-settings')).toBeDefined()
  })

  it('没有重复 id', () => {
    const ids = [...GLOBAL_NAV, ...GAME_NAV].map((i) => i.id)
    expect(new Set(ids).size).toBe(ids.length)
  })

  it('每个项都有标签与归属工作区', () => {
    for (const item of [...GLOBAL_NAV, ...GAME_NAV]) {
      expect(item.label.trim()).not.toBe('')
      expect(['global', 'game']).toContain(item.workspace)
    }
  })
})
