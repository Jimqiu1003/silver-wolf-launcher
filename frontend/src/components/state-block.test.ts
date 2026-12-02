import { describe, expect, it } from 'vitest'
import { STATE_DEFAULTS, fromFieldState } from './state-block'
import type { BlockState } from './state-block'

// 后端四态 → 界面状态的唯一转换点。
//
// 这条映射错了会怎样：unknown 被当成 ready，界面就会把"读不到"渲染成
// "一切正常"——本项目在会话状态和私钥 ACL 上各犯过一次同样的错。

describe('fromFieldState', () => {
  it('ok 且非空 → ready', () => {
    expect(fromFieldState('ok')).toBe('ready')
  })

  it('ok 但内容为空 → empty，而不是 ready', () => {
    // 空列表需要"空态提示"，与"有内容"是两种渲染
    expect(fromFieldState('ok', true)).toBe('empty')
  })

  it('unknown 必须映射为 unknown，不得落到 ready', () => {
    expect(fromFieldState('unknown')).toBe('unknown')
  })

  it('unavailable 与 error 各自独立', () => {
    expect(fromFieldState('unavailable')).toBe('unavailable')
    expect(fromFieldState('error')).toBe('error')
  })

  it('四种后端态都能映射，没有遗漏', () => {
    const mapped = (['ok', 'unknown', 'unavailable', 'error'] as const).map((s) =>
      fromFieldState(s),
    )
    expect(mapped).toEqual(['ready', 'unknown', 'unavailable', 'error'])
  })
})

describe('STATE_DEFAULTS', () => {
  it('六种非 ready 状态都有非空默认标题', () => {
    const nonReady: BlockState[] = [
      'loading',
      'empty',
      'error',
      'unavailable',
      'partial',
      'unknown',
    ]
    for (const s of nonReady) {
      expect(STATE_DEFAULTS[s].title.trim()).not.toBe('')
    }
  })

  it('只有错误态用 bad 色调', () => {
    expect(STATE_DEFAULTS.error.tone).toBe('bad')
    for (const s of ['loading', 'empty', 'unavailable', 'partial', 'unknown'] as BlockState[]) {
      expect(STATE_DEFAULTS[s].tone).not.toBe('bad')
    }
  })
})
