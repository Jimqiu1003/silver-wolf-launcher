import { describe, expect, it } from 'vitest'
import { canStart, modeLabel, phaseLabel, phaseTone, sessionBlocksStart, startGate } from './session'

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

describe('startGate（总览启动中心）', () => {
  it('一切正常时两个主操作都可用，且没有原因文案', () => {
    const gate = startGate({ session: false, sessionPhase: '', game: false, blockers: [] })
    expect(gate.official).toBe(true)
    expect(gate.private).toBe(true)
    expect(gate.officialReason).toBe('')
    expect(gate.privateReason).toBe('')
  })

  it('会话运行中时两个都禁用并说明原因', () => {
    const gate = startGate({ session: true, sessionPhase: 'running', game: false, blockers: [] })
    expect(gate.official).toBe(false)
    expect(gate.private).toBe(false)
    expect(gate.privateReason).toContain('会话')
  })

  it('会话状态未知时按禁用处理（不把读不到当成没有会话）', () => {
    const gate = startGate({ session: false, sessionPhase: 'unknown', game: false, blockers: [] })
    expect(gate.official).toBe(false)
    expect(gate.private).toBe(false)
    expect(gate.privateReason).toContain('未知')
  })

  it('游戏运行中时两个都禁用', () => {
    const gate = startGate({ session: false, sessionPhase: 'running', game: true, blockers: [] })
    expect(gate.official).toBe(false)
    expect(gate.private).toBe(false)
  })

  it('有阻断项时只挡私服，官方模式仍可用（它不改代理不注入）', () => {
    const gate = startGate({
      session: false,
      sessionPhase: '',
      game: false,
      blockers: ['端口不一致', '链路未就绪'],
    })
    expect(gate.official).toBe(true)
    expect(gate.private).toBe(false)
    expect(gate.privateReason).toContain('2')
  })
})
