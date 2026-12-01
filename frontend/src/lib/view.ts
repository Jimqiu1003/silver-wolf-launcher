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

/**
 * 从后端原样返回的对象里读出一个 Field。
 *
 * 为什么需要它：Go 侧的 Field 是 `State/Value/Message` 三个导出字段，
 * 而前端类型写的是 `state/value/message`。是否加 json tag 取决于后端实现，
 * 两种都可能出现（readiness.ts 也是因为这个原因做了双写兼容）。
 *
 * 只在这一个地方做兼容：散落在各个页面里写 `raw.State ?? raw.state`
 * 迟早会有人漏掉一处，然后那一处把"读不到"渲染成默认值。
 *
 * `empty` 是状态不可信时放的占位值——**组件必须按 state 分支**，
 * 不要因为 value 存在就直接展示它。
 */
export function pickField<T>(raw: unknown, empty: T): Field<T> {
  const o = (raw ?? {}) as Record<string, unknown>
  const rawState = o.State ?? o.state
  const message = (o.Message ?? o.message) as string | undefined
  const value = (o.Value ?? o.value) as T | undefined | null

  const state: FieldState =
    rawState === 'ok' || rawState === 'unknown' || rawState === 'unavailable' || rawState === 'error'
      ? rawState
      : // 零值状态不是"一切正常"（见 uiview/field.go 的 Normalize）
        'unknown'

  return {
    state,
    value: value === undefined || value === null ? empty : value,
    message: message || undefined,
  }
}

export type GamesView = Field<GameEntry[]>

// ── 后端 → 前端的归一 ─────────────────────────────────────
//
// 为什么需要一层：Go 侧的 uiview 结构体（Field、GameEntry、InstallView）
// **没有 json tag**，Wails 序列化出来的键是导出名（State/Value/ID/Installs…），
// 而 internal/app 的 State 有 tag（小写）。同一个应用里两种命名同时存在。
//
// 少了这一层，`games.state === 'ok'` 在真实 WebView 里恒为假——
// 界面会把"读到了两个游戏"渲染成"读不到游戏列表"。
// 这正是本项目反复踩的同一个坑（把读不到当成没有），所以归一放在这里统一做，
// 不在每个页面里各写一遍。

function str(v: unknown): string {
  return typeof v === 'string' ? v : ''
}

function strList(v: unknown): string[] {
  return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []
}

function pick(obj: Record<string, unknown>, ...keys: string[]): unknown {
  for (const key of keys) {
    if (key in obj) return obj[key]
  }
  return undefined
}

function normalizeInstall(raw: unknown): InstallView {
  const o = (raw ?? {}) as Record<string, unknown>
  return {
    id: str(pick(o, 'id', 'ID')),
    root: str(pick(o, 'root', 'Root')),
    executable: str(pick(o, 'executable', 'Executable')),
    version: pickField<string>(pick(o, 'version', 'Version'), ''),
    valid: pick(o, 'valid', 'Valid') === true,
  }
}

/** 归一单个游戏条目。没有 id 的条目返回 null（无法标识的东西不该进界面）。 */
export function normalizeGame(raw: unknown): GameEntry | null {
  if (!raw || typeof raw !== 'object') return null
  const o = raw as Record<string, unknown>
  const id = str(pick(o, 'id', 'ID'))
  if (!id) return null

  const installs = pickField<unknown[]>(pick(o, 'installs', 'Installs'), [])
  return {
    id,
    name: str(pick(o, 'name', 'Name')) || id,
    capabilities: strList(pick(o, 'capabilities', 'Capabilities')),
    missingCapabilities: strList(pick(o, 'missingCapabilities', 'MissingCapabilities')),
    installs: { ...installs, value: installs.value.map(normalizeInstall) },
  }
}

export function normalizeGames(raw: unknown): GameEntry[] {
  if (!Array.isArray(raw)) return []
  const out: GameEntry[] = []
  for (const item of raw) {
    const entry = normalizeGame(item)
    if (entry) out.push(entry)
  }
  return out
}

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

// ── 素材（P3）──────────────────────────────────────────────
//
// 素材是纯新增领域：内置图由后端程序生成（矢量），用户可替换为本地图片。
// 界面只读 Field，不拼路径、不下载、不合成——URI 是后端给的完整地址。

export type ArtworkImage = {
  URI: string
  Width: number
  Height: number
  /** true 表示用的是内置占位图（此时界面提供"替换图片"入口）。 */
  IsDefault: boolean
}

export type ArtworkView = {
  GameID: string
  Hero: Field<ArtworkImage>
  Card: Field<ArtworkImage>
}

// ── 活动（P3 起前置到 Dashboard 展示）──────────────────────
//
// 后端 BuildActivity 对**空历史**返回 Unavailable（"还没有操作记录"），
// 那是正常状态而不是错误：刚装好的程序本来就没有记录。
// 界面据 value 是否为空决定渲染空态，据 state 决定措辞。

export type ActivityEntry = {
  ID: string
  Kind: string
  /** 给人看的类型名，例如"启动私服模式"。 */
  KindLabel: string
  GameID: string
  Detail: string
  Result: string
  /** "成功 / 失败"这类可直接展示的结论。 */
  ResultLabel: string
  CreatedAt: string
}

export type ActivityView = Field<ActivityEntry[]>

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
