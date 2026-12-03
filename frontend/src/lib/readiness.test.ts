import { describe, expect, it } from 'vitest'
import { APP_FEATURES, isAppFeature, normalizeReadiness, parseReadiness } from './readiness'
import { visibleNavFor } from './nav'

// 就绪度是**门控**数据，解析错的代价是入口消失或空壳页面出现。
//
// 两条底线：
//   · 解析不出来 → 返回 {}，语义是"全部 supported"，不隐藏任何入口；
//   · 只有 state === 'ok' 的返回可信，其余一律视为读不到。

describe('parseReadiness：字段名大小写', () => {
  it('认 Go 导出字段名（PascalCase，无 json tag）', () => {
    const table = parseReadiness({
      state: 'ok',
      value: [{ Feature: 'activity', Readiness: 'not-implemented', Message: '缺写入点' }],
    })
    expect(table.activity).toBe('not-implemented')
  })

  it('认 json tag 后的小写字段名', () => {
    const table = parseReadiness({
      state: 'ok',
      value: [{ feature: 'activity', readiness: 'not-implemented', message: '缺写入点' }],
    })
    expect(table.activity).toBe('not-implemented')
  })

  it('大小写混用也认（不要因为字段名差异静默返回空表）', () => {
    const table = parseReadiness({
      state: 'ok',
      value: [
        { Feature: 'downloads', readiness: 'supported' },
        { feature: 'updates', Readiness: 'not-configured' },
      ],
    })
    expect(table).toEqual({ downloads: 'supported', updates: 'not-configured' })
  })
})

describe('parseReadiness：就绪度写法归一', () => {
  it('归一 Go 常量写法', () => {
    expect(normalizeReadiness('Supported')).toBe('supported')
    expect(normalizeReadiness('NotImplemented')).toBe('not-implemented')
    expect(normalizeReadiness('NotConfigured')).toBe('not-configured')
    expect(normalizeReadiness('Unavailable')).toBe('unavailable')
    expect(normalizeReadiness('Unsupported')).toBe('unsupported')
  })

  it('归一分隔符变体', () => {
    expect(normalizeReadiness('not_implemented')).toBe('not-implemented')
    expect(normalizeReadiness('not-implemented')).toBe('not-implemented')
    expect(normalizeReadiness('NOT IMPLEMENTED')).toBe('not-implemented')
    expect(normalizeReadiness('not configured')).toBe('not-configured')
  })

  it('无法识别的写法返回 null，不猜', () => {
    expect(normalizeReadiness('maybe')).toBeNull()
    expect(normalizeReadiness('')).toBeNull()
    expect(normalizeReadiness(undefined)).toBeNull()
    expect(normalizeReadiness(3)).toBeNull()
  })
})

describe('parseReadiness：整表状态', () => {
  it('state 非 ok 时整表不可信 → 返回 {}', () => {
    for (const state of ['unknown', 'unavailable', 'error']) {
      expect(
        parseReadiness({ state, value: [{ Feature: 'activity', Readiness: 'not-implemented' }] }),
      ).toEqual({})
    }
  })

  it('没有 state 字段时按 value 解析（宽容）', () => {
    expect(parseReadiness({ value: [{ Feature: 'activity', Readiness: 'not-implemented' }] })).toEqual(
      { activity: 'not-implemented' },
    )
  })

  it('垃圾输入一律返回 {}，不抛错', () => {
    for (const input of [null, undefined, 42, 'ok', [], {}, { state: 'ok' }, { state: 'ok', value: 3 }]) {
      expect(parseReadiness(input)).toEqual({})
    }
  })

  it('跳过未知功能与未知就绪度，不整表作废', () => {
    const table = parseReadiness({
      state: 'ok',
      value: [
        { Feature: 'telemetry', Readiness: 'supported' }, // 后端多给的功能
        { Feature: 'activity', Readiness: 'whatever' }, // 未知就绪度
        { Feature: 'logs', Readiness: 'supported' }, // 合法
        null,
        'oops',
      ],
    })
    expect(table).toEqual({ logs: 'supported' })
  })
})

describe('parseReadiness 与导航的联动', () => {
  it('缺省表不隐藏入口', () => {
    expect(visibleNavFor([], parseReadiness(null)).global).toHaveLength(5)
  })

  it('解析出的 not-implemented 真的隐藏入口', () => {
    const table = parseReadiness({
      state: 'ok',
      value: [{ Feature: 'activity', Readiness: 'NotImplemented' }],
    })
    const { global } = visibleNavFor([], table)
    expect(global.map((i) => i.id)).not.toContain('activity')
    expect(global.map((i) => i.id)).toContain('library')
  })

  it('读不到（非 ok）时不隐藏任何入口', () => {
    const table = parseReadiness({ state: 'error', value: [] })
    expect(visibleNavFor([], table).global).toHaveLength(5)
  })
})

describe('AppFeature 白名单', () => {
  it('只包含矩阵里的 9 个功能', () => {
    expect([...APP_FEATURES].sort()).toEqual(
      ['activity', 'components', 'downloads', 'library', 'logs', 'packages', 'search', 'settings', 'updates'],
    )
  })

  it('isAppFeature 拒绝未知标识', () => {
    expect(isAppFeature('logs')).toBe(true)
    expect(isAppFeature('telemetry')).toBe(false)
    expect(isAppFeature(1)).toBe(false)
  })
})
