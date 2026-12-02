import { describe, expect, it } from 'vitest'
import type { Readiness } from './nav'
import { ALL_NAV, GAME_NAV, GLOBAL_NAV, findNav, isNavVisible, visibleNav, visibleNavFor } from './nav'

// 导航按两轴生成，是任务书 §4 的硬要求。
//
// 这些测试守的是"该藏的必须藏、不该藏的不能藏"：
//   · 藏错了用户会看到一个点进去什么都不提供的页面；
//   · 藏多了用户会以为功能不存在。
//
// 两轴互相独立：
//   轴一 AppFeature + Readiness（应用级，与游戏无关）
//   轴二 Capability（游戏级，由适配器声明）

describe('轴二：游戏能力门控', () => {
  it('未声明能力的项始终显示', () => {
    const ids = visibleNav(GAME_NAV, []).map((i) => i.id)
    // dashboard 与 game-settings 不依赖适配器能力
    expect(ids).toEqual(['dashboard', 'game-settings'])
  })

  it('能力缺失时不显示对应入口', () => {
    const ids = visibleNav(GAME_NAV, []).map((i) => i.id)
    expect(ids).not.toContain('profiles')
    expect(ids).not.toContain('mods')
    expect(ids).not.toContain('server')
  })

  it('声明了能力才显示', () => {
    const ids = visibleNav(GAME_NAV, ['profile', 'mod-injection', 'external-server']).map(
      (i) => i.id,
    )
    expect(ids).toContain('profiles')
    expect(ids).toContain('mods')
    expect(ids).toContain('server')
  })

  it('HSR 的实测能力集得到 5 个游戏入口', () => {
    const hsr = ['private-server', 'mod-injection', 'profile', 'network-hook', 'external-server']
    const { game } = visibleNavFor(hsr)
    expect(game.map((i) => i.id)).toEqual([
      'dashboard',
      'profiles',
      'mods',
      'server',
      'game-settings',
    ])
  })

  it('network 已并入 game-settings，不再是独立入口', () => {
    const { game } = visibleNavFor(['network-hook'])
    expect(game.map((i) => i.id)).not.toContain('network')
  })
})

describe('轴一：应用级就绪度门控', () => {
  it('缺省 readiness 不隐藏任何入口', () => {
    const { global } = visibleNavFor([])
    expect(global.map((i) => i.id)).toEqual(GLOBAL_NAV.map((i) => i.id))
    expect(global).toHaveLength(8)
  })

  it('not-implemented 的项不出现（不是灰掉）', () => {
    const { global } = visibleNavFor([], { activity: 'not-implemented' })
    const ids = global.map((i) => i.id)
    // 直接不出现：列表里既没有禁用态也没有占位
    expect(ids).not.toContain('activity')
    expect(ids).toEqual(['library', 'downloads', 'updates', 'logs', 'settings', 'components', 'packages'])
  })

  it('其余四态一律仍然显示', () => {
    const states: Readiness[] = ['supported', 'not-configured', 'unavailable', 'unsupported']
    for (const readiness of states) {
      const ids = visibleNavFor([], { downloads: readiness }).global.map((i) => i.id)
      expect(ids).toContain('downloads')
    }
  })

  it('game-settings 受 APP:settings 就绪度门控', () => {
    const visible = visibleNavFor([]).game.map((i) => i.id)
    expect(visible).toContain('game-settings')

    const hidden = visibleNavFor([], { settings: 'not-implemented' }).game.map((i) => i.id)
    expect(hidden).not.toContain('game-settings')
    expect(hidden).toContain('dashboard')
  })

  it('全局区与游戏区都走同一套就绪度规则', () => {
    const { global, game } = visibleNavFor([], {
      logs: 'not-implemented',
      settings: 'not-implemented',
    })
    expect(global.map((i) => i.id)).not.toContain('logs')
    expect(global.map((i) => i.id)).not.toContain('settings')
    expect(game.map((i) => i.id)).not.toContain('game-settings')
  })
})

describe('两轴同时生效', () => {
  it('就绪度隐藏全局项，能力缺失隐藏游戏项，互不影响', () => {
    const { global, game } = visibleNavFor([], {
      activity: 'not-implemented',
      updates: 'not-configured',
    })
    expect(global.map((i) => i.id)).not.toContain('activity')
    expect(global.map((i) => i.id)).toContain('updates') // 需要配置 ≠ 未实现
    expect(game.map((i) => i.id)).toEqual(['dashboard', 'game-settings'])
  })

  it('两个轴都满足才出现', () => {
    // mods 需要 mod-injection；给了能力就出现，即便全局有 NI 项
    const withCap = visibleNavFor(['mod-injection'], { activity: 'not-implemented' })
    expect(withCap.game.map((i) => i.id)).toContain('mods')
    expect(withCap.global.map((i) => i.id)).not.toContain('activity')

    const withoutCap = visibleNavFor([], { activity: 'not-implemented' })
    expect(withoutCap.game.map((i) => i.id)).not.toContain('mods')
  })

  it('isNavVisible 与列表过滤结论一致', () => {
    const mods = findNav('mods')!
    expect(isNavVisible(mods, [])).toBe(false)
    expect(isNavVisible(mods, ['mod-injection'])).toBe(true)

    const activity = findNav('activity')!
    expect(isNavVisible(activity, [], { activity: 'not-implemented' })).toBe(false)
  })

  it('保留声明顺序，不排序', () => {
    // 顺序是设计决定（最常用的放前面），排序会打乱它
    const ids = visibleNav(GAME_NAV, ['mod-injection']).map((i) => i.id)
    expect(ids.indexOf('dashboard')).toBeLessThan(ids.indexOf('mods'))
  })
})

describe('导航表结构', () => {
  it('13 个入口：全局 8 + 游戏 5', () => {
    expect(GLOBAL_NAV).toHaveLength(8)
    expect(GAME_NAV).toHaveLength(5)
    expect(ALL_NAV).toHaveLength(13)
  })

  it('没有重复 id', () => {
    const ids = ALL_NAV.map((i) => i.id)
    expect(new Set(ids).size).toBe(ids.length)
  })

  it('每个项都有标签与归属工作区', () => {
    for (const item of ALL_NAV) {
      expect(item.label.trim()).not.toBe('')
      expect(['global', 'game']).toContain(item.workspace)
    }
  })

  it('workspace 字段与所在分组一致', () => {
    for (const item of GLOBAL_NAV) expect(item.workspace).toBe('global')
    for (const item of GAME_NAV) expect(item.workspace).toBe('game')
  })
})
