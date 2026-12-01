import { describe, expect, it } from 'vitest'
import { isUsable, normalizeGame, normalizeGames, pickField, valueOr } from './view'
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

describe('pickField', () => {
  it('认 Go 的导出字段名', () => {
    const f = pickField<string>({ State: 'ok', Value: 'v', Message: '' }, '')
    expect(f.state).toBe('ok')
    expect(f.value).toBe('v')
  })

  it('认小写 json tag', () => {
    const f = pickField<string>({ state: 'error', value: '', message: 'boom' }, '')
    expect(f.state).toBe('error')
    expect(f.message).toBe('boom')
  })

  it('缺状态或状态非法时落到 unknown，而不是 ok', () => {
    expect(pickField<string>({}, '').state).toBe('unknown')
    expect(pickField<string>({ State: 'OK' }, '').state).toBe('unknown')
  })

  it('value 为 null 时用占位值，界面不会读到 null', () => {
    const f = pickField<string[]>({ State: 'unavailable', Value: null }, [])
    expect(f.value).toEqual([])
  })
})

describe('normalizeGames（Go 结构与前端契约之间）', () => {
  it('把导出字段名转成前端字段名', () => {
    const games = normalizeGames([
      {
        ID: 'hsr',
        Name: '崩坏：星穹铁道',
        Capabilities: ['profile', 'mod-injection'],
        MissingCapabilities: ['external-server'],
        Installs: {
          State: 'ok',
          Value: [
            {
              ID: 'hsr-1',
              Root: 'D:\\Games\\HSR',
              Executable: 'StarRail.exe',
              Version: { State: 'ok', Value: '3.1.0', Message: '' },
              Valid: true,
            },
          ],
        },
      },
    ])

    expect(games).toHaveLength(1)
    expect(games[0].id).toBe('hsr')
    expect(games[0].name).toBe('崩坏：星穹铁道')
    expect(games[0].capabilities).toEqual(['profile', 'mod-injection'])
    expect(games[0].missingCapabilities).toEqual(['external-server'])
    expect(games[0].installs.state).toBe('ok')
    expect(games[0].installs.value[0].version).toEqual({ state: 'ok', value: '3.1.0', message: undefined })
  })

  it('小写输入原样通过（两套命名互不影响）', () => {
    const games = normalizeGames([
      { id: 'gi', name: '原神', capabilities: [], missingCapabilities: [], installs: { state: 'ok', value: [] } },
    ])
    expect(games[0]).toMatchObject({ id: 'gi', name: '原神', capabilities: [] })
  })

  it('没有 id 的条目被丢弃，而不是变成 id 为空的幽灵卡片', () => {
    expect(normalizeGame({ Name: '没有 id' })).toBeNull()
    expect(normalizeGames([{ Name: 'x' }, { ID: 'ok', Name: 'y' }])).toHaveLength(1)
  })

  it('非数组输入给空列表', () => {
    expect(normalizeGames(null)).toEqual([])
    expect(normalizeGames({})).toEqual([])
  })
})
