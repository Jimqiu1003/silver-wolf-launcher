import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// 配置档页面：四态渲染、两步删除、新建校验、调用抛错的降级。
//
// parseProfiles 是真实实现，不 mock：喂后端原样的返回形状进去，
// 这样才测得到"Go 零值结构体 → 没有激活"这条归一逻辑。
// 只 mock ../lib/api（Wails 绑定），与 Library.test.ts 的做法一致。

vi.mock('../lib/api', () => ({
  api: {
    profiles: vi.fn(),
    createProfile: vi.fn(),
    activateProfile: vi.fn(),
    deleteProfile: vi.fn(),
  },
  errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import Profiles from './Profiles.svelte'
import { api } from '../lib/api'

const profilesFn = api.profiles as unknown as ReturnType<typeof vi.fn>
const createFn = api.createProfile as unknown as ReturnType<typeof vi.fn>
const activateFn = api.activateProfile as unknown as ReturnType<typeof vi.fn>
const deleteFn = api.deleteProfile as unknown as ReturnType<typeof vi.fn>

// 后端原样形状（internal/uiview/profiles.go，camelCase tag）
const MAIN = {
  id: 'p-main',
  name: '主线进度',
  isActive: true,
  createdAt: '2026-11-30T21:05:00+08:00',
}
const CLEAN = {
  id: 'p-clean',
  name: '纯净存档',
  isActive: false,
  createdAt: '2026-12-01T09:12:00+08:00',
}
/** Go 零值 T{}：代表"没有激活的 Profile"，不是一条数据。 */
const ZERO = { id: '', name: '', isActive: false, createdAt: '' }

function okRaw(profiles: unknown[], active: unknown) {
  return { state: 'ok', value: { profiles, active } }
}

const OK = okRaw([MAIN, CLEAN], { state: 'ok', value: MAIN })

afterEach(cleanup)

beforeEach(() => {
  profilesFn.mockReset().mockResolvedValue(OK)
  createFn.mockReset().mockResolvedValue('已创建配置档：新配置')
  activateFn.mockReset().mockResolvedValue('已激活配置档：纯净存档')
  deleteFn.mockReset().mockResolvedValue('已删除配置档：纯净存档')
})

const button = (name: string) => screen.getByRole('button', { name }) as HTMLButtonElement

describe('ok 态', () => {
  it('渲染每个配置档：名称、创建时间、使用中标记', async () => {
    render(Profiles)

    expect(await screen.findByText('主线进度')).toBeTruthy()
    expect(screen.getByText('纯净存档')).toBeTruthy()
    expect(screen.getByText('使用中')).toBeTruthy()
    expect(screen.getByText(/2026-11-30 21:05/)).toBeTruthy()
    expect(screen.getByText(/2026-12-01 09:12/)).toBeTruthy()
  })

  it('激活中的行不给激活按钮，其它行给', async () => {
    render(Profiles)
    await screen.findByText('主线进度')

    expect(screen.queryByRole('button', { name: '激活 主线进度' })).toBeNull()
    expect(button('激活 纯净存档')).toBeTruthy()
  })
})

describe('四态的其它三种', () => {
  it('unavailable：说"不支持配置档"，而不是渲染空列表', async () => {
    profilesFn.mockResolvedValue({
      state: 'unavailable',
      value: null,
      message: '适配器没有实现 profile 能力',
    })
    render(Profiles)

    expect(await screen.findByText('这个游戏不支持配置档')).toBeTruthy()
    expect(screen.getByText('适配器没有实现 profile 能力')).toBeTruthy()
    // 关键：不能出现"还没有配置档"这种把读不到说成没有的文案
    expect(screen.queryByText('还没有配置档')).toBeNull()
    // 读不到列表时也不给新建入口（建了也没法核对）
    expect(screen.queryByLabelText('新建配置档')).toBeNull()
  })

  it('error：显示后端给的原因', async () => {
    profilesFn.mockResolvedValue({
      state: 'error',
      value: null,
      message: '读取配置目录失败：拒绝访问',
    })
    render(Profiles)

    expect(await screen.findByText('读取配置档失败')).toBeTruthy()
    expect(screen.getByText('读取配置目录失败：拒绝访问')).toBeTruthy()
    expect(screen.queryByText('还没有配置档')).toBeNull()
  })

  it('unknown：说状态未知，不猜成空列表', async () => {
    profilesFn.mockResolvedValue({ state: 'unknown', value: null })
    render(Profiles)

    expect(await screen.findByText('配置档状态未知')).toBeTruthy()
    expect(screen.queryByText('还没有配置档')).toBeNull()
  })

  it('ok 但列表为空：这才是"还没有配置档"，并给新建入口', async () => {
    profilesFn.mockResolvedValue(okRaw([], { state: 'unavailable', message: '没有激活的 Profile' }))
    render(Profiles)

    expect(await screen.findByText('还没有配置档')).toBeTruthy()
    expect(screen.getByLabelText('新建配置档')).toBeTruthy()
    // 空列表 ≠ 不支持
    expect(screen.queryByText('这个游戏不支持配置档')).toBeNull()
  })

  it('ok 但 value 为 null：仍按读不到处理，不落成空列表', async () => {
    profilesFn.mockResolvedValue({ state: 'ok', value: null })
    render(Profiles)

    await screen.findByText('读取配置档失败')
    expect(screen.queryByText('还没有配置档')).toBeNull()
  })
})

describe('active 层', () => {
  it('active.value 为 null 时提示"没有激活"，列表照常渲染', async () => {
    // 零值 T{} 在 parseProfiles 里折成 null + unavailable
    profilesFn.mockResolvedValue(okRaw([CLEAN], { state: 'ok', value: ZERO }))
    render(Profiles)

    expect(await screen.findByText('纯净存档')).toBeTruthy()
    expect(screen.getByText(/没有激活/)).toBeTruthy()
    // 没有激活时不该出现"使用中"标记
    expect(screen.queryByText('使用中')).toBeNull()
  })
})

describe('新建', () => {
  it('名称为空时按钮禁用，输入后可提交', async () => {
    render(Profiles)
    await screen.findByText('主线进度')

    expect(button('新建配置').disabled).toBe(true)

    await fireEvent.input(screen.getByLabelText('新建配置档'), { target: { value: '新版存档' } })
    expect(button('新建配置').disabled).toBe(false)
  })

  it('提交后用名称调用 createProfile，并重新加载列表', async () => {
    render(Profiles)
    await screen.findByText('主线进度')

    await fireEvent.input(screen.getByLabelText('新建配置档'), { target: { value: ' 新版存档 ' } })
    await fireEvent.click(button('新建配置'))

    expect(createFn).toHaveBeenCalledWith('新版存档')
    expect(await screen.findByText('已创建配置档：新配置')).toBeTruthy()
    // 首屏 + 动作后各一次
    expect(profilesFn).toHaveBeenCalledTimes(2)
  })
})

describe('删除：两步确认', () => {
  it('第一次点击只进入确认态，不调用 deleteProfile', async () => {
    render(Profiles)
    await screen.findByText('纯净存档')

    await fireEvent.click(button('删除 纯净存档'))

    expect(deleteFn).not.toHaveBeenCalled()
    expect(button('确认删除 纯净存档')).toBeTruthy()
    expect(button('取消删除 纯净存档')).toBeTruthy()
  })

  it('确认后才调用 deleteProfile', async () => {
    render(Profiles)
    await screen.findByText('纯净存档')

    await fireEvent.click(button('删除 纯净存档'))
    expect(deleteFn).not.toHaveBeenCalled()

    await fireEvent.click(button('确认删除 纯净存档'))
    expect(deleteFn).toHaveBeenCalledWith('p-clean')
  })

  it('取消后回到初始态，仍然不删除', async () => {
    render(Profiles)
    await screen.findByText('纯净存档')

    await fireEvent.click(button('删除 纯净存档'))
    await fireEvent.click(button('取消删除 纯净存档'))

    expect(deleteFn).not.toHaveBeenCalled()
    expect(screen.queryByRole('button', { name: '确认删除 纯净存档' })).toBeNull()
  })

  it('删除激活中的配置档时，确认态额外警示', async () => {
    render(Profiles)
    await screen.findByText('主线进度')

    await fireEvent.click(button('删除 主线进度'))
    expect(screen.getByText(/这是正在使用的配置档/)).toBeTruthy()
    expect(button('确认删除 主线进度').disabled).toBe(true)
    expect(deleteFn).not.toHaveBeenCalled()
  })
})

describe('异常降级', () => {
  it('接口抛错时显示错误文字，不崩溃', async () => {
    profilesFn.mockRejectedValue(new Error('绑定未上线：Profiles'))
    render(Profiles)

    expect(await screen.findByText('读取配置档失败')).toBeTruthy()
    expect(screen.getByText('绑定未上线：Profiles')).toBeTruthy()
    expect(screen.queryByText('还没有配置档')).toBeNull()
  })
})

it('快照预览后才切换，旧空档不会覆盖设置', async () => {
  profilesFn.mockResolvedValue(okRaw([{ ...MAIN, snapshot: null }, { ...CLEAN, snapshot: {
    client: 'C:/Game', server: 'D:/Server', version: '4.7.0', mods: true, enabled: ['Example'], total: 2,
  } }], { state: 'ok', value: MAIN }))
  render(Profiles)
  expect(await screen.findByText(/旧版仅保存/)).toBeTruthy()
  expect(screen.getByText('MOD 1 / 2')).toBeTruthy()
  await fireEvent.click(button('切换配置'))
  expect(activateFn).not.toHaveBeenCalled()
  await fireEvent.click(button('确认应用'))
  expect(activateFn).toHaveBeenCalledWith('p-clean')
})
