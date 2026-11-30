import { describe, expect, it } from 'vitest'
import { deriveUpdateView, type UpdateInput } from './update'

const base: UpdateInput = {
  status: { latest: '0.9.0', available: true, error: '', channel: 'release' },
  sessionActive: false,
  sessionUnknown: false,
  busy: false,
  trustConfigured: true,
}

describe('未下载时不能应用', () => {
  it('有可用更新时只能下载，不能应用', () => {
    const v = deriveUpdateView(base)
    expect(v.phase).toBe('available')
    expect(v.canDownload).toBe(true)
    expect(v.canApply).toBe(false)
  })

  it('完全没有下载记录时也没有应用入口', () => {
    const v = deriveUpdateView({
      ...base,
      status: { latest: '', available: false, error: '', channel: '' },
    })
    expect(v.canApply).toBe(false)
    expect(v.canDownload).toBe(false)
  })
})

describe('校验失败时不能应用', () => {
  it('未通过校验的下载不能应用', () => {
    const v = deriveUpdateView({
      ...base,
      staged: { version: '0.9.0', signed: true, verified: false },
    })
    expect(v.canApply).toBe(false)
    expect(v.reason).toContain('校验')
  })

  it('未签名的下载不能应用', () => {
    const v = deriveUpdateView({
      ...base,
      staged: { version: '0.9.0', signed: false, verified: true },
    })
    expect(v.canApply).toBe(false)
    expect(v.reason).toContain('签名')
  })

  it('未配置信任根时整体禁用应用', () => {
    const v = deriveUpdateView({
      ...base,
      trustConfigured: false,
      staged: { version: '0.9.0', signed: false, verified: true },
    })
    expect(v.canApply).toBe(false)
    expect(v.reason).toContain('公钥')
  })

  it('校验通过且已签名才允许应用', () => {
    const v = deriveUpdateView({
      ...base,
      staged: { version: '0.9.0', signed: true, verified: true },
    })
    expect(v.canApply).toBe(true)
    expect(v.reason).toBe('')
  })
})

describe('活动会话期间禁用替换和回退', () => {
  it('会话进行中：下载、应用、回退全部禁用', () => {
    const v = deriveUpdateView({
      ...base,
      sessionActive: true,
      staged: { version: '0.9.0', signed: true, verified: true },
    })
    expect(v.canDownload).toBe(false)
    expect(v.canApply).toBe(false)
    expect(v.canRollback).toBe(false)
    expect(v.reason).toContain('会话')
  })

  it('状态未知时同样禁用（保守）', () => {
    const v = deriveUpdateView({
      ...base,
      sessionUnknown: true,
      staged: { version: '0.9.0', signed: true, verified: true },
    })
    expect(v.canApply).toBe(false)
    expect(v.canRollback).toBe(false)
    expect(v.reason).toContain('无法确定')
  })
})

describe('后端错误正确展示', () => {
  it('检查失败时把错误原文带到界面，并保留回退入口', () => {
    const v = deriveUpdateView({
      ...base,
      status: { latest: '', available: false, error: '仓库无法匿名访问', channel: '' },
    })
    expect(v.phase).toBe('error')
    expect(v.reason).toContain('仓库无法匿名访问')
    expect(v.canDownload).toBe(false)
    expect(v.canRollback).toBe(true)
  })
})

describe('更新渠道不可用时的展示', () => {
  it('只有 tag 没有发布包时不提供下载', () => {
    const v = deriveUpdateView({
      ...base,
      status: { latest: '0.9.0', available: true, error: '', channel: 'tag' },
    })
    expect(v.phase).toBe('unavailable')
    expect(v.canDownload).toBe(false)
    expect(v.reason).toContain('没有可下载')
  })
})

describe('防止重复提交危险操作', () => {
  it('操作进行中时所有按钮禁用', () => {
    const v = deriveUpdateView({
      ...base,
      busy: true,
      staged: { version: '0.9.0', signed: true, verified: true },
    })
    expect(v.canDownload).toBe(false)
    expect(v.canApply).toBe(false)
    expect(v.canRollback).toBe(false)
    expect(v.phase).toBe('applying')
  })
})
