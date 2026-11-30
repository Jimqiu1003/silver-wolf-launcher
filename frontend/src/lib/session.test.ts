import { describe, expect, it } from 'vitest'
import { canStart, modeLabel, phaseLabel, phaseTone, sessionBlocksStart } from './session'

describe('phaseLabel', () => {
  it('翻译已知阶段', () => {
    expect(phaseLabel('starting')).toBe('正在启动')
    expect(phaseLabel('running')).toBe('运行中')
    expect(phaseLabel('cleaning')).toBe('正在收尾')
    expect(phaseLabel('failed')).toBe('启动失败')
    expect(phaseLabel('holding')).toBe('已占用')
  })

  it('未知阶段原样返回，不抛异常', () => {
    expect(phaseLabel('weird')).toBe('weird')
  })

  it('空字符串给占位符', () => {
    expect(phaseLabel('')).toBe('未知')
  })
})

describe('modeLabel', () => {
  it('官方与私服分开', () => {
    expect(modeLabel('official')).toBe('官方服')
    expect(modeLabel('private')).toBe('私服')
  })

  it('未知模式按私服处理', () => {
    expect(modeLabel('')).toBe('私服')
  })
})

describe('canStart', () => {
  it('一切正常时允许启动', () => {
    expect(canStart({ session: false, game: false, blockers: [] })).toBe(true)
  })

  it('已有会话时禁止', () => {
    expect(canStart({ session: true, game: false, blockers: [] })).toBe(false)
  })

  it('游戏已在运行时禁止', () => {
    expect(canStart({ session: false, game: true, blockers: [] })).toBe(false)
  })

  it('有阻断项时禁止', () => {
    expect(canStart({ session: false, game: false, blockers: ['端口不一致'] })).toBe(false)
  })
})

describe('sessionBlocksStart', () => {
  it('会话存在即阻断', () => {
    expect(sessionBlocksStart(true)).toBe(true)
    expect(sessionBlocksStart(false)).toBe(false)
  })
})

describe('phaseTone', () => {
  it('失败用 bad，其余用 ok', () => {
    expect(phaseTone('failed')).toBe('bad')
    expect(phaseTone('running')).toBe('ok')
    expect(phaseTone('starting')).toBe('ok')
  })
})
