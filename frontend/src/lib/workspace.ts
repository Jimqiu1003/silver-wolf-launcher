// 工作区状态：当前游戏、每游戏的导航位置、全局区位置。
//
// 设计依据：docs/0.9.5-UI-INFORMATION-ARCHITECTURE.md §2、任务书 §4
//
// 三条硬要求（任务书原文）：
//   1. 切换游戏**不得**终止或重置后台任务
//   2. **不得**自动启动或停止游戏
//   3. 必须**保留每个游戏的导航状态**
//
// 这三条的共同点是：它们都不能靠"组件里存个变量"实现。
// 第 3 条需要一个 per-game 的路由记忆；第 1、2 条要求切换动作是**纯状态变更**——
// 不能顺手触发任何副作用（启动进程、重连、清空列表）。
//
// 所以这个 store 只有一个方法会改变状态，且不做任何 IO。

import {
  DEFAULT_GAME_ROUTE,
  DEFAULT_GLOBAL_ROUTE,
  findNav,
  isNavVisible,
  type AppFeature,
  type NavItem,
  type Readiness,
} from './nav'

export type WorkspaceView = {
  /** 当前游戏 ID；null 表示还没选过 */
  activeGameId: string | null
  /** 每个游戏记住自己的导航位置 */
  routeByGame: Record<string, string>
  /** 全局区当前位置 */
  globalRoute: string
  /** 当前展示的是全局区还是游戏区 */
  workspace: 'global' | 'game'
}

export function createWorkspace(): WorkspaceView {
  return {
    activeGameId: null,
    routeByGame: {},
    globalRoute: DEFAULT_GLOBAL_ROUTE,
    workspace: 'game',
  }
}

/**
 * 切换当前游戏。
 *
 * **只改状态，不产生副作用。** 不启动、不停止、不清空任何东西。
 * 返回新对象（不原地改），这样 Svelte 的响应式能正确触发，
 * 也方便测试断言"旧对象没被改"。
 */
export function switchGame(state: WorkspaceView, gameId: string): WorkspaceView {
  if (!gameId) return state
  return {
    ...state,
    activeGameId: gameId,
    // 切到该游戏上次停留的页面；没有记录就用默认落点
    workspace: 'game',
    routeByGame: {
      ...state.routeByGame,
      [gameId]: state.routeByGame[gameId] ?? DEFAULT_GAME_ROUTE,
    },
  }
}

/** 当前游戏的导航位置。没有选中游戏，或该游戏没有记录时给默认值。 */
export function currentGameRoute(state: WorkspaceView): string {
  if (!state.activeGameId) return DEFAULT_GAME_ROUTE
  return state.routeByGame[state.activeGameId] ?? DEFAULT_GAME_ROUTE
}

/**
 * 在游戏区导航。
 *
 * 只记录"该游戏去哪了"。全局区的位置单独存，切回来时不会丢。
 */
export function navigateGame(state: WorkspaceView, routeId: string): WorkspaceView {
  if (!state.activeGameId) return state
  const item = findNav(routeId)
  // 未知路由不写入：防止拼写错误悄悄变成一个新页面
  if (!item || item.workspace !== 'game') return state

  return {
    ...state,
    workspace: 'game',
    routeByGame: { ...state.routeByGame, [state.activeGameId]: routeId },
  }
}

/** 在全局区导航。 */
export function navigateGlobal(state: WorkspaceView, routeId: string): WorkspaceView {
  const item = findNav(routeId)
  if (!item || item.workspace !== 'global') return state
  return { ...state, workspace: 'global', globalRoute: routeId }
}

/** 当前该渲染哪个路由 id（不论在哪个工作区）。 */
export function currentRoute(state: WorkspaceView): string {
  return state.workspace === 'global' ? state.globalRoute : currentGameRoute(state)
}

/**
 * 判断当前路由是否对应该游戏可见（两轴）。
 *
 * 用于"能力或就绪度变了以后当前页面不再合法"的情况（例如某个游戏不再声明
 * mod-injection，或某功能被标成 not-implemented）。
 * 返回 false 时界面应回落到该工作区的默认落点，而不是渲染一个不该出现的页面。
 *
 * readiness 缺省为空对象：缺省项视为 supported，与 nav.ts 的规则一致。
 */
export function routeAvailable(
  state: WorkspaceView,
  capabilities: readonly string[],
  readiness: Partial<Record<AppFeature, Readiness>> = {},
): boolean {
  const item = findNav(currentRoute(state))
  if (!item) return false
  return isNavVisible(item, capabilities, readiness)
}

/**
 * 解析出真正该渲染的路由 id。
 *
 * 当前路由被隐藏时按"本工作区默认落点 → 本工作区第一个可见项"回落，
 * 而不是把用户留在空白页上。默认落点本身也被隐藏时（例如 library 未实现）
 * 取第一个可见项，避免出现"导航有项、内容区空白"。
 */
export function resolveRoute(
  state: WorkspaceView,
  nav: { global: NavItem[]; game: NavItem[] },
): string {
  const group = state.workspace === 'global' ? nav.global : nav.game
  const id = currentRoute(state)
  if (group.some((item) => item.id === id)) return id

  const preferred = state.workspace === 'global' ? DEFAULT_GLOBAL_ROUTE : DEFAULT_GAME_ROUTE
  if (group.some((item) => item.id === preferred)) return preferred
  return group.find((item) => !item.topbar)?.id ?? DEFAULT_GAME_ROUTE
}

/** 面板标题与副标题，供顶栏显示。 */
export function routeLabel(state: WorkspaceView): string {
  const item = findNav(currentRoute(state))
  return item?.label ?? ''
}
