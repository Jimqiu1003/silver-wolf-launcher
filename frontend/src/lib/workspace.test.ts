import { describe, expect, it } from 'vitest'
import {
  createWorkspace,
  currentGameRoute,
  currentRoute,
  navigateGame,
  navigateGlobal,
  resolveRoute,
  routeAvailable,
  routeLabel,
  switchGame,
} from './workspace'
import { visibleNavFor } from './nav'

// 任务书 §4 的三条硬要求：
//   切换游戏不重置后台任务、不自动启停游戏、保留每游戏导航状态。
//
// 前两条靠"切换只做纯状态变更"保证——这个 store 没有任何 IO，
// 所以只要它不隐式触发副作用就成立。第三条有直接测试。

describe('切换游戏', () => {
  it('切换只改状态，不产生副作用', () => {
    const s = createWorkspace()
    const next = switchGame(s, 'hsr')
    expect(next.activeGameId).toBe('hsr')
    // 原对象未被修改（纯函数）
    expect(s.activeGameId).toBeNull()
  })

  it('每个游戏的导航位置独立保留', () => {
    let s = createWorkspace()
    s = switchGame(s, 'hsr')
    s = navigateGame(s, 'mods')

    // 切到另一个游戏
    s = switchGame(s, 'genshin')
    expect(currentGameRoute(s)).toBe('dashboard') // 新游戏回到默认落点
    s = navigateGame(s, 'game-settings')

    // 切回 hsr —— 必须回到 mods
    s = switchGame(s, 'hsr')
    expect(currentGameRoute(s)).toBe('mods')

    // 再切回 genshin —— 必须回到 game-settings
    s = switchGame(s, 'genshin')
    expect(currentGameRoute(s)).toBe('game-settings')
  })

  it('切到新游戏时不会再问已记录的路由', () => {
    let s = createWorkspace()
    s = switchGame(s, 'hsr')
    s = navigateGame(s, 'logs')
    s = switchGame(s, 'other')
    // other 首次进入应落默认页，而不是继承 hsr 的 logs
    expect(currentGameRoute(s)).toBe('dashboard')
  })
})

describe('全局区与游戏区互不干扰', () => {
  it('去全局区再回来，游戏区位置不变', () => {
    let s = createWorkspace()
    s = switchGame(s, 'hsr')
    s = navigateGame(s, 'dashboard')

    s = navigateGlobal(s, 'downloads')
    expect(s.workspace).toBe('global')
    expect(currentRoute(s)).toBe('downloads')

    // 回到游戏区（通过导航到一个游戏页）
    s = navigateGame(s, 'dashboard')
    expect(s.workspace).toBe('game')
    expect(currentRoute(s)).toBe('dashboard')
  })

  it('全局区位置在切换游戏时保留', () => {
    let s = createWorkspace()
    s = navigateGlobal(s, 'activity')
    const before = s.globalRoute

    s = switchGame(s, 'hsr')
    expect(s.globalRoute).toBe(before)
  })
})

describe('非法输入', () => {
  it('空游戏 ID 不改变状态', () => {
    const s = createWorkspace()
    expect(switchGame(s, '')).toBe(s)
  })

  it('未知路由不写入（防止拼写错误变成新页面）', () => {
    let s = createWorkspace()
    s = switchGame(s, 'hsr')
    const before = currentGameRoute(s)
    s = navigateGame(s, 'nonexistent-page')
    expect(currentGameRoute(s)).toBe(before)
  })

  it('把全局路由当游戏路由导航无效', () => {
    let s = createWorkspace()
    s = switchGame(s, 'hsr')
    const before = currentGameRoute(s)
    s = navigateGame(s, 'downloads') // downloads 属于全局区
    expect(currentGameRoute(s)).toBe(before)
  })

  it('没有选中游戏时导航游戏区无效', () => {
    const s = createWorkspace()
    expect(navigateGame(s, 'mods')).toBe(s)
  })
})

describe('能力变化后的路由合法性', () => {
  it('能力缺失时当前路由不合法（应回落 dashboard）', () => {
    let s = createWorkspace()
    s = switchGame(s, 'hsr')
    s = navigateGame(s, 'mods')

    // 游戏声明了 mod-injection → 合法
    expect(routeAvailable(s, ['mod-injection'])).toBe(true)
    // 不再声明 → 非法
    expect(routeAvailable(s, [])).toBe(false)
  })

  it('无能力要求的页面始终合法', () => {
    let s = createWorkspace()
    s = switchGame(s, 'any')
    s = navigateGame(s, 'dashboard')
    expect(routeAvailable(s, [])).toBe(true)
  })
})

describe('顶栏标题', () => {
  it('返回当前路由的标签', () => {
    let s = createWorkspace()
    s = switchGame(s, 'hsr')
    s = navigateGame(s, 'server')
    expect(routeLabel(s)).toBe('服务端')

    s = navigateGlobal(s, 'downloads')
    expect(routeLabel(s)).toBe('下载')
  })
})

describe('就绪度门控后的路由合法性', () => {
  it('not-implemented 的全局页不再合法', () => {
    const s = navigateGlobal(createWorkspace(), 'activity')
    // 缺省 readiness：不隐藏，页面合法
    expect(routeAvailable(s, [])).toBe(true)
    expect(routeAvailable(s, [], { activity: 'not-implemented' })).toBe(false)
  })

  it('其余就绪度不使页面非法', () => {
    const s = navigateGlobal(createWorkspace(), 'downloads')
    for (const readiness of ['supported', 'not-configured', 'unavailable', 'unsupported'] as const) {
      expect(routeAvailable(s, [], { downloads: readiness })).toBe(true)
    }
  })

  it('游戏设置页受 APP:settings 就绪度门控', () => {
    let s = createWorkspace()
    s = switchGame(s, 'hsr')
    s = navigateGame(s, 'game-settings')
    expect(routeAvailable(s, [])).toBe(true)
    expect(routeAvailable(s, [], { settings: 'not-implemented' })).toBe(false)
  })
})

describe('路由回落', () => {
  it('当前页合法时原样返回', () => {
    let s = createWorkspace()
    s = switchGame(s, 'hsr')
    s = navigateGame(s, 'dashboard')
    expect(resolveRoute(s, visibleNavFor([]))).toBe('dashboard')
  })

  it('当前页被隐藏时回落到本工作区默认落点', () => {
    const s = navigateGlobal(createWorkspace(), 'activity')
    const nav = visibleNavFor([], { activity: 'not-implemented' })
    expect(resolveRoute(s, nav)).toBe('library')
  })

  it('默认落点也被隐藏时取第一个可见项（不渲染空白内容区）', () => {
    // 先站在全局区的默认落点上（library）
    const s = navigateGlobal(createWorkspace(), 'library')
    expect(s.globalRoute).toBe('library')
    const nav = visibleNavFor([], { library: 'not-implemented' })
    expect(resolveRoute(s, nav)).toBe('downloads')
  })

  it('能力变化后游戏区回落到 dashboard', () => {
    let s = createWorkspace()
    s = switchGame(s, 'hsr')
    s = navigateGame(s, 'mods')
    // 该游戏不再声明 mod-injection
    expect(resolveRoute(s, visibleNavFor([]))).toBe('dashboard')
  })
})
