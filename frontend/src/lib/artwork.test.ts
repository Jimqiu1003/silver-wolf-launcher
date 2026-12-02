import { beforeEach, describe, expect, it, vi } from 'vitest'

// 素材/活动的加载层是"后端没合完也能跑"的关键，因此这里逐个失败路径都覆盖：
// 方法缺失、调用抛错、返回结构不认。三者都必须降级成 unavailable，而不是抛出去。

vi.mock('./api', () => ({
  api: {
    artwork: vi.fn(),
    activity: vi.fn(),
    setArtwork: vi.fn(),
    resetArtwork: vi.fn(),
  },
  errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import { api } from './api'
import {
  ARTWORK_PENDING,
  EMPTY_IMAGE,
  loadActivity,
  loadArtwork,
  normalizeActivity,
  normalizeArtwork,
  placeholderArtwork,
} from './artwork'

const artwork = vi.fn()
const activity = vi.fn()

beforeEach(() => {
  // 每个用例都重建绑定：有的用例会 delete 掉方法模拟"后端未合并"，
  // 重置 mock 状态并不会把删掉的属性装回去。
  artwork.mockReset()
  activity.mockReset()
  ;(api as Record<string, unknown>).artwork = artwork
  ;(api as Record<string, unknown>).activity = activity
})

describe('loadArtwork 的降级', () => {
  it('绑定缺失时返回 unavailable 而不是抛错', async () => {
    // 模拟"后端还没合并"：方法根本不存在
    delete (api as { artwork?: unknown }).artwork
    const view = await loadArtwork('hsr')
    expect(view.GameID).toBe('hsr')
    expect(view.Hero.state).toBe('unavailable')
    expect(view.Hero.message).toBe(ARTWORK_PENDING)
    expect(view.Card.state).toBe('unavailable')
    expect(view.Hero.value.URI).toBe('')
  })

  it('调用抛错时把后端原文带出来', async () => {
    artwork.mockRejectedValue(new Error('method not found'))
    const view = await loadArtwork('hsr')
    expect(view.Hero.state).toBe('unavailable')
    expect(view.Hero.message).toContain(ARTWORK_PENDING)
    expect(view.Hero.message).toContain('method not found')
  })

  it('没有游戏时给出中性原因，不去调后端', async () => {
    const view = await loadArtwork('')
    expect(artwork).not.toHaveBeenCalled()
    expect(view.Hero.state).toBe('unavailable')
    expect(view.Hero.message).toBe('还没有选择游戏')
  })

  it('返回结构不认得时当作未就绪', async () => {
    artwork.mockResolvedValue(null)
    const view = await loadArtwork('hsr')
    expect(view.Hero.state).toBe('unavailable')
  })

  it('返回的是另一个 Field（没有 Hero/Card）时也当作未就绪，而不是两个没有原因的 unknown', async () => {
    // 后端还没合并时，调用可能落到别的方法上并返回一个扁平 Field
    artwork.mockResolvedValue({ State: 'ok', Value: [], Message: '' })
    const view = await loadArtwork('hsr')
    expect(view.Hero.state).toBe('unavailable')
    expect(view.Hero.message).toBe(ARTWORK_PENDING)
    expect(view.GameID).toBe('hsr')
  })
})

describe('normalizeArtwork', () => {
  it('认 Go 的导出字段名（State/Value/Message、URI/Width/Height/IsDefault）', async () => {
    artwork.mockResolvedValue({
      GameID: 'hsr',
      Hero: {
        State: 'ok',
        Value: { URI: 'http://127.0.0.1/hero.webp', Width: 1600, Height: 600, IsDefault: true },
        Message: '',
      },
      Card: {
        State: 'error',
        Value: { URI: '', Width: 0, Height: 0, IsDefault: false },
        Message: '生成失败',
      },
    })
    const view = await loadArtwork('hsr')
    expect(view.Hero.state).toBe('ok')
    expect(view.Hero.value).toMatchObject({ URI: 'http://127.0.0.1/hero.webp', Width: 1600, IsDefault: true })
    expect(view.Card.state).toBe('error')
    expect(view.Card.message).toBe('生成失败')
  })

  it('认小写字段名（加了 json tag 的后端）', () => {
    const view = normalizeArtwork({
      gameId: 'gi',
      hero: { state: 'ok', value: { uri: 'x.png', width: 32, height: 16, isDefault: false } },
      card: { state: 'unknown', value: null, message: '读不到' },
    })
    expect(view.GameID).toBe('gi')
    expect(view.Hero.value).toMatchObject({ URI: 'x.png', Width: 32, Height: 16, IsDefault: false })
    expect(view.Card.state).toBe('unknown')
    // value 为空时回落占位图，保证组件里永远不会读到 undefined
    expect(view.Card.value.URI).toBe('')
  })

  it('缺少状态时按 unknown 处理，不当作 ok', () => {
    const view = normalizeArtwork({ Hero: {}, Card: {} })
    expect(view.Hero.state).toBe('unknown')
    expect(view.Card.state).toBe('unknown')
  })
})

describe('占位视图', () => {
  it('placeholderArtwork 两路都是 unavailable 且带占位值', () => {
    const view = placeholderArtwork('hsr', '素材服务尚未就绪')
    expect(view.Hero.state).toBe('unavailable')
    expect(view.Card.state).toBe('unavailable')
    expect(view.Hero.value).toEqual(EMPTY_IMAGE)
  })
})

describe('loadActivity 的降级', () => {
  it('绑定缺失时给空数组 + 未就绪原因', async () => {
    delete (api as { activity?: unknown }).activity
    const view = await loadActivity()
    expect(view.state).toBe('unavailable')
    expect(view.value).toEqual([])
    expect(view.message).toContain('活动服务尚未就绪')
  })

  it('调用抛错时同样是空数组，界面能走空态', async () => {
    activity.mockRejectedValue(new Error('boom'))
    const view = await loadActivity()
    expect(view.value).toEqual([])
    expect(view.message).toContain('boom')
  })

  it('后端对空历史的 unavailable 原样保留', async () => {
    activity.mockResolvedValue({
      State: 'unavailable',
      Value: null,
      Message: '还没有操作记录',
    })
    const view = await loadActivity()
    expect(view.state).toBe('unavailable')
    expect(view.message).toBe('还没有操作记录')
    expect(view.value).toEqual([])
  })

  it('按后端真实形状（camelCase）逐字段解析', () => {
    const view = normalizeActivity({
      state: 'ok',
      value: [
        {
          id: '1',
          kind: 'session.start.private',
          kindLabel: '启动私服模式',
          gameId: 'hsr',
          detail: '已启动',
          result: 'ok',
          resultLabel: '成功',
          createdAt: '2026-12-01T19:00:00Z',
        },
      ],
    })
    expect(view.state).toBe('ok')
    expect(view.value).toHaveLength(1)
    // 每个字段都要落到正确的键上：只验一个字段会漏掉"其余读成 undefined"
    expect(view.value[0]).toEqual({
      id: '1',
      kind: 'session.start.private',
      kindLabel: '启动私服模式',
      gameId: 'hsr',
      detail: '已启动',
      result: 'ok',
      resultLabel: '成功',
      createdAt: '2026-12-01T19:00:00Z',
    })
  })

  it('PascalCase 输入也能读（与服务其它归一函数一致）', () => {
    const view = normalizeActivity({
      State: 'ok',
      Value: [{ ID: '1', Kind: 'session.start.private', KindLabel: '启动私服模式', Result: 'ok' }],
    })
    expect(view.state).toBe('ok')
    expect(view.value[0].kindLabel).toBe('启动私服模式')
    expect(view.value[0].id).toBe('1')
  })

  it('无法标识的条目被丢弃，不渲染空行', () => {
    const view = normalizeActivity({ state: 'ok', value: [null, 42, 'x', {}, { id: '9' }] })
    expect(view.value).toHaveLength(1)
    expect(view.value[0].id).toBe('9')
  })
})
