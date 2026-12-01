import { describe, expect, it } from 'vitest'
import { isUsable, valueOr } from './view'
import type { Field, FieldState } from './view'

// Field<T> 的语义测试。
//
// 这些断言看起来琐碎，但它们守的是本项目的两条历史教训：
// 拿不到的状态被当成正常值，用户就会按错误的前提操作。

describe('Field 状态语义', () => {
  it('只有 ok 可用', () => {
    for (const s of ['unknown', 'unavailable', 'error'] as FieldState[]) {
      const f: Field<number> = { state: s, value: 0 }
      expect(isUsable(f)).toBe(false)
    }
    expect(isUsable({ state: 'ok', value: 0 })).toBe(true)
  })

  it('valueOr 不会把未知值当真实值', () => {
    const unknown: Field<string> = { state: 'unknown', value: '', message: '读不到' }
    expect(valueOr(unknown, '默认')).toBe('默认')

    const ok: Field<string> = { state: 'ok', value: '真实值' }
    expect(valueOr(ok, '默认')).toBe('真实值')
  })

  it('ok 但值为零值时仍返回零值而不是 fallback', () => {
    // 这一条容易写错：用 `f.value || fallback` 会把合法的 0 / '' 吞掉
    const zero: Field<number> = { state: 'ok', value: 0 }
    expect(valueOr(zero, 999)).toBe(0)

    const empty: Field<string> = { state: 'ok', value: '' }
    expect(valueOr(empty, '默认')).toBe('')
  })

  it('error 状态保留 message 供界面展示', () => {
    const f: Field<number> = { state: 'error', value: 0, message: '探测失败: 权限不足' }
    expect(isUsable(f)).toBe(false)
    expect(f.message).toContain('权限不足')
  })
})
