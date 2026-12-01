// 界面视图契约的类型定义。
//
// 与后端 internal/uiview 一一对应。核心是 Field<T>：
// 每个值都带状态与原因，因为**布尔无法表达"不知道"**。
//
// 这个项目已经两次栽在这上面：
//   - 会话状态读不出来时被渲染成"未运行"
//   - 私钥 ACL 解析失败被判成"安全"
//
// 因此这里不允许把 state 忽略掉直接读 value。
// 验收依据：docs/0.9.5-UI-INFORMATION-ARCHITECTURE.md §4、§7

export type FieldState = 'ok' | 'unknown' | 'unavailable' | 'error'

export type Field<T> = {
  /** 值是否可信。只有 'ok' 才是真实值。 */
  state: FieldState
  value: T
  /** 状态原因，界面必须能展示。 */
  message?: string
}

/** 只有 ok 可以当作真实值使用。 */
export function isUsable<T>(f: Field<T>): boolean {
  return f.state === 'ok'
}

/**
 * 取可用值，否则返回 fallback。
 *
 * 不要写 `f.value ?? fallback`：那样会把"拿不到"的零值当成真实值。
 */
export function valueOr<T>(f: Field<T>, fallback: T): T {
  return isUsable(f) ? f.value : fallback
}

export type GamesView = Field<GameEntry[]>

export type GameEntry = {
  id: string
  name: string
  capabilities: string[]
  /** 该游戏**缺少**的能力。界面据此隐藏入口，而不是灰掉。 */
  missingCapabilities: string[]
  installs: Field<InstallView[]>
}

export type InstallView = {
  id: string
  root: string
  executable: string
  version: Field<string>
  valid: boolean
}

export type ModsView = Field<ModsData>

export type ModsData = {
  items: ModView[]
  /** 非空时必须显示警告，不要让用户自己发现。 */
  conflicts: ConflictView[]
}

export type ModView = {
  name: string
  dirName: string
  relPath: string
  enabled: boolean
  /** false 时禁用开关并显示 reason。 */
  canToggle: boolean
  reason?: string
}

export type ConflictView = {
  kind: string
  names: string[]
  reason: string
}

export type PackagesView = Field<PackageView[]>

export type PackageView = {
  key: string
  name: string
  /** current / update-available / skipped / not-installed / unknown */
  verdict: string
  message: string
  /** 是否需要主动提示更新（只有"可更新"为真）。 */
  prompt: boolean
  latest: string
  deployed: string
  skipped: string
}
