// 导航模型。
//
// 设计依据：docs/0.9.5-UI-INFORMATION-ARCHITECTURE.md §2
//
// 关键约束（任务书 §4）：导航项按**游戏实际能力**生成，不支持的功能不显示。
// 这里刻意把"能力 → 入口"的对应关系写成数据，而不是散在组件里的 if：
// 将来加能力只改这张表，不改组件。
//
// 注意：哪些页面需要门控，取决于能力枚举最终是否扩充（B-4 待定）。
// 因此 `capability` 字段是可选的——没有对应能力的项一律显示。
// 这张表是本文件唯一需要随 B-4 调整的地方。

export type Workspace = 'global' | 'game'

/** 后端 core.Capability 的字符串形式。 */
export type Capability =
  | 'private-server'
  | 'mod-injection'
  | 'profile'
  | 'network-hook'
  | 'external-server'

export type NavItem = {
  id: string
  label: string
  workspace: Workspace
  /** 需要该能力才显示；未指定表示始终显示。 */
  capability?: Capability
}

/** 全局工作区。不随游戏变化，因此没有能力门控。 */
export const GLOBAL_NAV: NavItem[] = [
  { id: 'library', label: '游戏库', workspace: 'global' },
  { id: 'downloads', label: '下载', workspace: 'global' },
  { id: 'updates', label: '更新', workspace: 'global' },
  { id: 'activity', label: '活动', workspace: 'global' },
  { id: 'settings', label: '设置', workspace: 'global' },
]

/**
 * 游戏工作区。
 *
 * 顺序即界面顺序，把最常用的放前面。
 * `network` 不在列表里：按 B-3 的决定已并入 `game-settings`。
 */
export const GAME_NAV: NavItem[] = [
  { id: 'dashboard', label: '总览', workspace: 'game' },
  // Profiles 尚未在所有游戏上实现，用能力门控
  { id: 'profiles', label: '配置', workspace: 'game', capability: 'profile' },
  { id: 'mods', label: 'MOD', workspace: 'game', capability: 'mod-injection' },
  { id: 'components', label: '组件', workspace: 'game' },
  { id: 'packages', label: '包', workspace: 'game' },
  { id: 'server', label: '服务端', workspace: 'game', capability: 'external-server' },
  // 原 Network 页并入这里（代理、证书、网络诊断）
  { id: 'game-settings', label: '游戏设置', workspace: 'game' },
  { id: 'logs', label: '日志', workspace: 'game' },
]

/** 全部导航项。 */
export const ALL_NAV: NavItem[] = [...GLOBAL_NAV, ...GAME_NAV]

/**
 * 按能力过滤出可见导航项。
 *
 * 规则：`capability` 未指定 → 显示；指定了 → 必须在 capabilities 里。
 *
 * **不要**改成"灰掉不支持的项"：灰掉的入口暗示"再配一下就能用"，
 * 而真相是"这个游戏没有这个功能"。这两种情况用户要做的事完全不同。
 */
export function visibleNav(items: NavItem[], capabilities: readonly string[]): NavItem[] {
  const have = new Set(capabilities)
  return items.filter((item) => !item.capability || have.has(item.capability))
}

/** 某个游戏的可见导航（全局 + 游戏区）。 */
export function visibleNavFor(capabilities: readonly string[]): {
  global: NavItem[]
  game: NavItem[]
} {
  return {
    // 全局区不依赖能力，但仍走同一个过滤函数，避免将来有人只改一处
    global: visibleNav(GLOBAL_NAV, capabilities),
    game: visibleNav(GAME_NAV, capabilities),
  }
}

/** 按 id 找导航项；找不到返回 undefined。 */
export function findNav(id: string): NavItem | undefined {
  return ALL_NAV.find((item) => item.id === id)
}

/**
 * 默认落点。
 *
 * 任务书 §2：默认页是"上次使用的游戏的 Dashboard"。
 * 这里只给"没有上次记录时"的兜底，历史值由 workspace store 提供。
 */
export const DEFAULT_GAME_ROUTE = 'dashboard'
export const DEFAULT_GLOBAL_ROUTE = 'library'
