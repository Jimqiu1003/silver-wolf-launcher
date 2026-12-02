import { describe, expect, it } from 'vitest'
import { errText } from './api'

// 这个函数决定用户看到什么。真机上它曾经把一整串 Wails JSON 直接糊到界面上。
describe('errText', () => {
  it('Error 取 message', () => {
    expect(errText(new Error('配置读取失败'))).toBe('配置读取失败')
  })

  it('普通字符串原样返回', () => {
    expect(errText('服务端未在运行。')).toBe('服务端未在运行。')
  })

  it('Wails 的 JSON 错误串只留 message', () => {
    const raw =
      '{"message":"发送停止信号失败（该服务端可能不是由本 CLI 启动）：The handle is invalid.","cause":{},"kind":"RuntimeError"}'
    expect(errText(raw)).toBe(
      '发送停止信号失败（该服务端可能不是由本 CLI 启动）：The handle is invalid.',
    )
  })

  it('对象形状的 Wails 错误也取 message', () => {
    expect(errText({ message: '权限不足', kind: 'RuntimeError', cause: {} })).toBe('权限不足')
  })

  it('JSON 但没有 message 时保持原文，不丢信息', () => {
    const raw = '{"code":500,"detail":"boom"}'
    expect(errText(raw)).toBe(raw)
  })

  it('看着像 JSON 但解析失败时保持原文', () => {
    const raw = '{不是 JSON'
    expect(errText(raw)).toBe(raw)
  })

  it('message 为空串时不当成有效内容', () => {
    expect(errText('{"message":"   "}')).toBe('{"message":"   "}')
  })

  it('数字与其他类型退化为字符串', () => {
    expect(errText(42)).toBe('42')
    expect(errText(null)).toBe('null')
    expect(errText(undefined)).toBe('undefined')
  })
})
