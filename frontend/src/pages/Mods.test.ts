import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// MOD 管理的核心行为：四态各自说什么、开关传什么参数、失败后状态在哪、
// 冲突有没有被摆在明面上。
//
// 这一页最容易被写坏的两处，正是本项目的两条历史教训：
//   1. 读不到渲染成"没有"（unavailable 显示空列表）；
//   2. 开关乐观更新后失败不回滚（界面显示已启用，磁盘上仍带 DISABLED 前缀）。

vi.mock('../lib/api', () => ({
  api: { mods: vi.fn(), toggleMod: vi.fn() },
  errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import Mods from './Mods.svelte'
import { api } from '../lib/api'
import { modCountDisabled, parseMods } from '../lib/mods'
import type { ConflictView, ModView, ModsView } from '../lib/view'

const modsFn = api.mods as unknown as ReturnType<typeof vi.fn>
const toggleFn = api.toggleMod as unknown as ReturnType<typeof vi.fn>

afterEach(cleanup)

beforeEach(() => {
  modsFn.mockReset()
  toggleFn.mockReset()
})

function okView(items: ModView[], conflicts: ConflictView[] = []): ModsView {
  return { state: 'ok', value: { items, conflicts } }
}

const FLUFFY: ModView = {
  name: 'Fluffy',
  dirName: 'Fluffy',
  relPath: 'Fluffy',
  enabled: true,
  canToggle: true,
  reason: '',
}

const NEON: ModView = {
  name: 'Neon',
  dirName: 'DISABLEDNeon',
  relPath: 'DISABLEDNeon',
  enabled: false,
  canToggle: true,
  reason: '',
}

const BROKEN: ModView = {
  name: '',
  dirName: 'DISABLED',
  relPath: 'DISABLED',
  enabled: false,
  canToggle: false,
  reason: '目录名只有禁用前缀，无法恢复原名',
}

function sw(el: HTMLElement): HTMLButtonElement {
  return el as HTMLButtonElement
}

describe('四态渲染', () => {
  it('ok 态渲染条目与汇总数字', async () => {
    modsFn.mockResolvedValue(okView([FLUFFY, NEON, { ...FLUFFY, name: 'Glass', dirName: 'Glass', relPath: 'Glass' }]))

    render(Mods)

    // 名字优先用 name；NEON 的 name 与 dirName 不同，两栏都该出现
    expect(await screen.findByText('Fluffy')).toBeTruthy()
    expect(screen.getByText('Neon')).toBeTruthy()
    expect(screen.getByText('DISABLEDNeon')).toBeTruthy()

    // 汇总：总数 / 已启用 / 已禁用。
    // 数字在 <b> 里，所以按整块 textContent 断言，而不是逐文本节点匹配。
    const stats = screen.getByRole('group', { name: 'MOD 统计' })
    expect(stats.textContent).toContain('总数 3')
    expect(stats.textContent).toContain('已启用 2')
    expect(stats.textContent).toContain('已禁用 1')

    // 行内状态文字（不只靠颜色）。汇总里的「已启用」「已禁用」也是同一段文字，
    // 所以限定到 .tag，避免把统计标签数进来。
    expect(screen.getAllByText('已启用', { selector: '.tag' }).length).toBe(2)
    expect(screen.getAllByText('已禁用', { selector: '.tag' }).length).toBe(1)

    // 开关状态跟着条目走：已启用 → aria-checked=true，已禁用 → false
    expect(screen.getAllByRole('switch').length).toBe(3)
    expect(
      screen.getByRole('switch', { name: '切换 Fluffy' }).getAttribute('aria-checked'),
    ).toBe('true')
    expect(screen.getByRole('switch', { name: '切换 Neon' }).getAttribute('aria-checked')).toBe(
      'false',
    )
  })

  it('unavailable 态说的是"未配置"，不是"还没有 MOD"', async () => {
    modsFn.mockResolvedValue({
      state: 'unavailable',
      value: null,
      message: '未检测到 MOD 目录；请先在 XXMI 中配置 SRMI importer',
    })

    render(Mods)

    expect(await screen.findByText('未配置 SRMI MOD 目录')).toBeTruthy()
    expect(screen.getByText(/未检测到 MOD 目录/)).toBeTruthy()
    // 关键：不得退化成空列表，也不得出现汇总
    expect(screen.queryByText('还没有 MOD')).toBeNull()
    expect(screen.queryByRole('group', { name: 'MOD 统计' })).toBeNull()
    expect(screen.queryAllByRole('switch').length).toBe(0)
  })

  it('error 态显示后端给的原因', async () => {
    modsFn.mockResolvedValue({
      state: 'error',
      value: null,
      message: '扫描 MOD 失败: 拒绝访问',
    })

    render(Mods)

    expect(await screen.findByText('读取 MOD 列表失败')).toBeTruthy()
    expect(screen.getByText(/扫描 MOD 失败: 拒绝访问/)).toBeTruthy()
    expect(screen.queryByText('还没有 MOD')).toBeNull()
  })

  it('unknown 态不冒充"正常"或"没有"', async () => {
    modsFn.mockResolvedValue({ state: 'unknown', value: null, message: '' })

    render(Mods)

    expect(await screen.findByText('MOD 状态未知')).toBeTruthy()
    expect(screen.queryByText('还没有 MOD')).toBeNull()
  })

  it('读取抛错时落到 error，而不是空列表', async () => {
    modsFn.mockRejectedValue(new Error('method not found'))

    render(Mods)

    expect(await screen.findByText('读取 MOD 列表失败')).toBeTruthy()
    expect(screen.getByText('method not found')).toBeTruthy()
    expect(screen.queryByText('还没有 MOD')).toBeNull()
  })

  it('ok 但一个 MOD 都没有时才是空态', async () => {
    modsFn.mockResolvedValue(okView([]))

    render(Mods)

    expect(await screen.findByText('还没有 MOD')).toBeTruthy()
    expect(screen.getByRole('group', { name: 'MOD 统计' }).textContent).toContain('总数 0')
  })
})

describe('启停开关', () => {
  it('canToggle 为 false 时开关禁用，并把 reason 显示出来', async () => {
    modsFn.mockResolvedValue(okView([BROKEN]))

    render(Mods)

    const button = sw(await screen.findByRole('switch', { name: '切换 DISABLED' }))
    expect(button.disabled).toBe(true)
    expect(screen.getByText('目录名只有禁用前缀，无法恢复原名')).toBeTruthy()
    // 点不动的开关也有明确文案，而不是沉默
    expect(screen.getByText('不可切换')).toBeTruthy()
  })

  it('点击已启用的传 false，点击已禁用的传 true', async () => {
    modsFn.mockResolvedValue(okView([FLUFFY, NEON]))
    toggleFn.mockResolvedValue('已禁用 Fluffy')

    render(Mods)

    await fireEvent.click(await screen.findByRole('switch', { name: '切换 Fluffy' }))
    await waitFor(() => expect(toggleFn).toHaveBeenCalledWith('Fluffy', false))

    // 上一次操作结束后开关必须重新可用，否则第二次点击会被自己挡住
    await waitFor(() =>
      expect(sw(screen.getByRole('switch', { name: '切换 Neon' })).disabled).toBe(false),
    )

    await fireEvent.click(screen.getByRole('switch', { name: '切换 Neon' }))
    await waitFor(() => expect(toggleFn).toHaveBeenCalledWith('DISABLEDNeon', true))
  })

  it('成功后重读列表（改名可能连带改变路径与冲突）', async () => {
    modsFn.mockResolvedValue(okView([FLUFFY]))
    toggleFn.mockResolvedValue('已禁用 Fluffy')

    render(Mods)
    await fireEvent.click(await screen.findByRole('switch', { name: '切换 Fluffy' }))

    await waitFor(() => expect(modsFn).toHaveBeenCalledTimes(2))
    expect(await screen.findByText('已禁用 Fluffy')).toBeTruthy()
  })

  it('调用期间开关进入 pending，挡住连点', async () => {
    let release: (v: string) => void = () => {}
    modsFn.mockResolvedValue(okView([FLUFFY, NEON]))
    toggleFn.mockImplementation(
      () =>
        new Promise<string>((resolve) => {
          release = resolve
        }),
    )

    render(Mods)
    await fireEvent.click(await screen.findByRole('switch', { name: '切换 Fluffy' }))

    await waitFor(() =>
      expect(sw(screen.getByRole('switch', { name: '切换 Fluffy' })).disabled).toBe(true),
    )
    expect(screen.getByText('切换中…')).toBeTruthy()
    // 同一时刻另一次点击不该发出第二个请求
    await fireEvent.click(screen.getByRole('switch', { name: '切换 Neon' }))
    expect(toggleFn).toHaveBeenCalledTimes(1)

    release('已禁用 Fluffy')
    await waitFor(() =>
      expect(sw(screen.getByRole('switch', { name: '切换 Fluffy' })).disabled).toBe(false),
    )
  })

  it('toggleMod 抛错时开关保持原状态并显示错误', async () => {
    modsFn.mockResolvedValue(okView([FLUFFY]))
    toggleFn.mockRejectedValue(new Error('目标名称已存在'))

    render(Mods)
    const button = await screen.findByRole('switch', { name: '切换 Fluffy' })
    expect(button.getAttribute('aria-checked')).toBe('true')

    await fireEvent.click(button)

    expect(await screen.findByText('目标名称已存在')).toBeTruthy()
    // 没有乐观更新 → 失败后仍是后端状态，不需要（也没有）回滚逻辑
    expect(screen.getByRole('switch', { name: '切换 Fluffy' }).getAttribute('aria-checked')).toBe(
      'true',
    )
  })
})

describe('冲突警告', () => {
  const CONFLICT: ConflictView = {
    kind: 'duplicate-name',
    names: ['Fluffy', 'DISABLEDFluffy'],
    reason: '同一个 MOD 存在多个副本：全部启用时加载顺序不确定。',
  }

  it('conflicts 非空时警告可见，含类型、文件名与原因', async () => {
    modsFn.mockResolvedValue(okView([FLUFFY], [CONFLICT]))

    render(Mods)

    expect(await screen.findByText(/检测到 1 处冲突/)).toBeTruthy()
    expect(screen.getByText('重复名称')).toBeTruthy()
    expect(screen.getByText('Fluffy、DISABLEDFluffy')).toBeTruthy()
    expect(screen.getByText(/全部启用时加载顺序不确定/)).toBeTruthy()
  })

  it('conflicts 为空时不显示警告', async () => {
    modsFn.mockResolvedValue(okView([FLUFFY]))

    render(Mods)

    expect(await screen.findByText('Fluffy')).toBeTruthy()
    expect(screen.queryByText(/处冲突/)).toBeNull()
    expect(screen.queryByLabelText('MOD 冲突')).toBeNull()
  })
})

describe('parseMods', () => {
  it('PascalCase 键也能读（防御：Go 侧未必都有 json tag）', () => {
    const view = parseMods({
      State: 'ok',
      Value: {
        Items: [
          {
            Name: 'Fluffy',
            DirName: 'Fluffy',
            RelPath: 'Fluffy',
            Enabled: true,
            CanToggle: true,
            Reason: '',
          },
        ],
        Conflicts: [{ Kind: 'case-collision', Names: ['A', 'a'], Reason: '仅大小写不同' }],
      },
    })

    expect(view.state).toBe('ok')
    expect(view.value.items.length).toBe(1)
    expect(view.value.items[0]).toEqual({
      name: 'Fluffy',
      dirName: 'Fluffy',
      relPath: 'Fluffy',
      enabled: true,
      canToggle: true,
      reason: '',
    })
    expect(view.value.conflicts[0].kind).toBe('case-collision')
    expect(view.value.conflicts[0].names).toEqual(['A', 'a'])
  })

  it('外层 state 非 ok 时原样传出，不伪造空列表的"正常"', () => {
    const missing = parseMods(null)
    expect(missing.state).toBe('unknown')

    const unavailable = parseMods({ state: 'unavailable', message: '未检测到 MOD 目录' })
    expect(unavailable.state).toBe('unavailable')
    expect(unavailable.message).toBe('未检测到 MOD 目录')
  })

  it('value 不是对象时给 error 态', () => {
    const notObject = parseMods({ state: 'ok', value: 42 })
    expect(notObject.state).toBe('error')
    expect(notObject.message).toBe('返回数据不是对象')

    const nullValue = parseMods({ state: 'ok', value: null })
    expect(nullValue.state).toBe('error')
    expect(nullValue.message).toBe('返回数据不是对象')
  })

  it('坏数据不崩：items/conflicts 非数组当空，坏条目丢弃', () => {
    const view = parseMods({
      state: 'ok',
      value: {
        items: [null, 42, 'x', {}, { relPath: 'OnlyPath' }],
        conflicts: [null, 1, {}, { kind: 'reserved-name' }],
      },
    })

    expect(view.state).toBe('ok')
    // {} 与 null/42/'x' 都不可标识 → 丢弃；只有 relPath 的条目保留
    expect(view.value.items.length).toBe(1)
    expect(view.value.items[0].relPath).toBe('OnlyPath')
    expect(view.value.items[0].name).toBe('')
    expect(view.value.items[0].reason).toBe('')

    // 空冲突条目丢弃，有 kind 的保留，names 缺失给空数组
    expect(view.value.conflicts.length).toBe(1)
    expect(view.value.conflicts[0].kind).toBe('reserved-name')
    expect(view.value.conflicts[0].names).toEqual([])
  })

  it('items 非数组时不崩，当空数组', () => {
    const view = parseMods({ state: 'ok', value: { items: 'nope', conflicts: 'nope' } })
    expect(view.state).toBe('ok')
    expect(view.value.items).toEqual([])
    expect(view.value.conflicts).toEqual([])
  })

  it('enabled / canToggle 只认真正的 true', () => {
    const view = parseMods({
      state: 'ok',
      value: { items: [{ relPath: 'A', enabled: 'true', canToggle: 1 }] },
    })

    expect(view.value.items[0].enabled).toBe(false)
    expect(view.value.items[0].canToggle).toBe(false)
  })
})

describe('modCountDisabled', () => {
  it('统计已禁用数量（enabled 非 true 都算禁用）', () => {
    const view = parseMods({
      state: 'ok',
      value: {
        items: [
          { relPath: 'A', enabled: true },
          { relPath: 'B', enabled: false },
          { relPath: 'C' },
          { relPath: 'D', enabled: 'true' },
        ],
      },
    })

    expect(view.value.items.length).toBe(4)
    expect(modCountDisabled(view.value)).toBe(3)
  })
})
