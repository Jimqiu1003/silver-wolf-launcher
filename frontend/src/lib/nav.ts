// 导航模型（两轴）。
//
// 设计依据：docs/0.9.5/PAGE-CAPABILITY-MATRIX.md §5-§6、CAPABILITY-ARCHITECTURE-ADR.md 决策三
//
// 为什么是两轴：
//   页面可见性由两个**互相独立**的东西决定——
//     · 应用级功能是否已实现（AppFeature + Readiness）：与游戏无关，Downloads/Search 这类
//       功能不该要求每个适配器各实现一份；
//     · 该游戏是否具备某类机制（Capability）：由适配器声明，例如 profile / mod-injection。
//   把两者塞进一个枚举是本项目 B-4 争议的根因，因此这里保持两个字段、两套语义。
//
// 关键区别（ADR 决策四）：
//   「声明了能力」≠「后端实现了功能」。
//   NotImplemented 的入口**不出现**，不是灰掉——灰掉暗示"再配一下就能用"，
//   而真相是"还没做"，用户该做的事完全不同。

export type Workspace = 'global' | 'game'

/** 后端 core.Capability 的字符串形式（游戏级，由适配器声明）。 */
export type Capability =
  | 'private-server'
  | 'game-settings'
  | 'mod-injection'
  | 'profile'
  | 'network-hook'
  | 'external-server'

/** 后端 AppFeature 的字符串形式（应用级，与具体游戏无关）。 */
export type AppFeature =
  | 'library'
  | 'downloads'
  | 'updates'
  | 'activity'
  | 'search'
  | 'logs'
  | 'settings'
  | 'components'
  | 'packages'

/** 五态就绪模型（ADR 决策四）。 */
export type Readiness =
  | 'supported'
  | 'not-configured'
  | 'unavailable'
  | 'unsupported'
  | 'not-implemented'

export type NavItem = {
  id: string
  label: string
  workspace: Workspace
  /** 应用级就绪度门控：not-implemented 时不出现。 */
  appFeature?: AppFeature
  /** 游戏能力门控：未指定表示不依赖能力。 */
  capability?: Capability
  /** 任一独立资源区可用时显示资源中心。 */
  anyFeatures?: AppFeature[]
  /** 可通过顶栏打开的全局路由。 */
  topbar?: boolean
}

export const GLOBAL_NAV: NavItem[] = [
  { id: 'library', label: '游戏库', workspace: 'global', appFeature: 'library' },
  { id: 'activity', label: '活动', workspace: 'global', appFeature: 'activity' },
  { id: 'resources', label: '资源中心', workspace: 'global', anyFeatures: ['components', 'packages'] },
  { id: 'settings', label: '设置', workspace: 'global', appFeature: 'settings' },
  { id: 'tasks', label: '任务中心', workspace: 'global', appFeature: 'downloads', topbar: true },
]

export const GAME_NAV: NavItem[] = [
  { id: 'dashboard', label: '总览', workspace: 'game' },
  { id: 'mods', label: 'MOD', workspace: 'game', capability: 'mod-injection' },
  { id: 'server', label: '服务端', workspace: 'game', capability: 'external-server' },
  // 各游戏共有的操作保持固定顺序，专属入口放在后面。
  { id: 'profiles', label: '配置', workspace: 'game', capability: 'profile' },
]

export function featureVisible(feature: AppFeature, readiness: Partial<Record<AppFeature, Readiness>>) {
  return readiness[feature] !== 'not-implemented' && readiness[feature] !== 'unsupported'
}

/** 全部导航项。 */
export const ALL_NAV: NavItem[] = [...GLOBAL_NAV, ...GAME_NAV]

/** 单个导航项是否可见（两轴规则）。 */
export function isNavVisible(
  item: NavItem,
  capabilities: readonly string[],
  readiness: Partial<Record<AppFeature, Readiness>> = {},
): boolean {
  if (item.appFeature && !featureVisible(item.appFeature, readiness)) return false
  if (item.anyFeatures && !item.anyFeatures.some((feature) => featureVisible(feature, readiness))) return false
  // 轴二：游戏能力。未声明要求即不门控。
  if (!item.capability) return true
  return capabilities.includes(item.capability)
}

/**
 * 按两轴过滤出可见导航项。
 *
 * **不要**改成"灰掉不支持的项"：见文件头的说明。
 * readiness 缺省为空对象，缺省项视为 supported——后端就绪度绑定尚未上线时，
 * 不该因此误藏任何入口。
 */
export function visibleNav(
  items: NavItem[],
  capabilities: readonly string[],
  readiness: Partial<Record<AppFeature, Readiness>> = {},
): NavItem[] {
  return items.filter((item) => isNavVisible(item, capabilities, readiness))
}

/** 某个游戏的可见导航（全局 + 游戏区）。 */
export function visibleNavFor(
  capabilities: readonly string[],
  readiness: Partial<Record<AppFeature, Readiness>> = {},
): { global: NavItem[]; game: NavItem[] } {
  return {
    // 全局区同样走同一个过滤函数：应用级就绪度对两组都生效
    global: visibleNav(GLOBAL_NAV, capabilities, readiness),
    game: visibleNav(GAME_NAV, capabilities, readiness),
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
