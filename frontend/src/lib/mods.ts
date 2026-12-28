// MOD 视图的归一。
//
// 后端形状（internal/uiview/games.go，P4 起带 camelCase json tag）：
//
//	ModsView     = Field[ModsData]
//	ModsData     { items []ModView, conflicts []ConflictView }
//	ModView      { name, dirName, relPath, enabled, canToggle, reason }
//	ConflictView { kind, names, reason }
//
// 两层语义不同，不能合并判断：
//   · 外层 state 说明"MOD 目录读没读到"——未配置 SRMI 是 unavailable，
//     扫描报错是 error（见 internal/app/views.go 的 Mods 与 uiview.BuildMods）；
//   · items 为空才代表真的"一个 MOD 都没有"。
//
// 所以 state !== 'ok' 时绝不返回 ok + 空列表：那正是本项目反复踩的
// "把读不到渲染成没有"（view.ts 顶部注释里的两次事故）。
//
// 关键字段的双写（items/Items、enabled/Enabled…）不是为兼容而兼容：
// uiview 的旧结构体没有 json tag，internal/app 的 State 有，两种命名在同一个
// 应用里都出现过（见 view.ts 关于 pickField 的长注释）。归一函数同时被测试
// 夹具与真实返回值喂数据，双写让两者走同一条路径。
import { pickField } from './view'
import type { ConflictView, ModView, ModsData, ModsView, ModIndex } from './view'

/**
 * 外层不可用时的占位值。
 *
 * **它不是数据**：页面必须按 state 分支之后才读 value（pickField 的契约）。
 * 之所以不写成 null，是因为 ModsView 的 value 类型是 ModsData；
 * 之所以要有注释，是因为"空列表"在界面里恰好等价于"你还没有 MOD"——
 * 一旦谁绕过 state 直接渲染，就会把不可用画成空态。
 */
const EMPTY: ModsData = { items: [], conflicts: [] }

function pick(o: Record<string, unknown>, ...keys: string[]): unknown {
  for (const key of keys) {
    if (key in o) return o[key]
  }
  return undefined
}

function str(v: unknown): string {
  return typeof v === 'string' ? v : ''
}

function strList(v: unknown): string[] {
  return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []
}

function obj(v: unknown): Record<string, unknown> | null {
  return v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : null
}

/** items / conflicts 非数组时当空数组：某一栏读不到不等于整张视图不可用。 */
function list(d: Record<string, unknown>, ...keys: string[]): unknown[] {
  const v = pick(d, ...keys)
  return Array.isArray(v) ? v : []
}

/**
 * 归一单个 MOD。
 *
 * 没有 relPath 也没有 dirName 的条目返回 null——它是启用/禁用的入参，
 * 也是这一行唯一的身份；渲染一个既不能标识也不能操作的空行只会误导。
 */
function normalizeMod(raw: unknown): ModView | null {
  const o = obj(raw)
  if (!o) return null

  const dirName = str(pick(o, 'dirName', 'DirName'))
  const relPath = str(pick(o, 'relPath', 'RelPath')) || dirName
  if (!relPath) return null

  const d = obj(o.detail)
  return {
    ...(d && typeof d.group === 'string' ? { detail: {
      group: d.group, tags: strList(d.tags), favorite: d.favorite === true, preview: d.preview === true,
      notes: str(d.notes), author: str(d.author), issue: str(d.issue),
      modified: typeof d.modified === 'number' ? d.modified : 0,
    } } : {}),
    name: str(pick(o, 'name', 'Name')),
    dirName,
    relPath,
    // 只有真正的 true 才算启用：'true' / 1 这类值不能让界面把禁用画成启用
    enabled: pick(o, 'enabled', 'Enabled') === true,
    // 同上：能不能切换必须显式授权，缺字段时按"不能"处理并显示 reason
    canToggle: pick(o, 'canToggle', 'CanToggle') === true,
    reason: str(pick(o, 'reason', 'Reason')),
  }
}

/** 归一一条冲突。三者全空的条目没有信息量，丢弃。 */
function normalizeConflict(raw: unknown): ConflictView | null {
  const o = obj(raw)
  if (!o) return null

  const kind = str(pick(o, 'kind', 'Kind'))
  const names = strList(pick(o, 'names', 'Names'))
  const reason = str(pick(o, 'reason', 'Reason'))
  if (!kind && !names.length && !reason) return null

  return { kind, names, reason }
}

/**
 * 把后端原始返回归一成 ModsView。
 *
 * 传 null/undefined（绑定缺失）时 pickField 落到 unknown，原样传出，
 * 界面该说"状态未知"，而不是"你还没有 MOD"。
 */
export function parseMods(raw: unknown): ModsView {
  const outer = pickField<ModsData | null>(raw, null)
  if (outer.state !== 'ok') {
    // 原样传出：状态与原因都来自后端，value 只放占位（见 EMPTY 注释）
    return { state: outer.state, value: EMPTY, message: outer.message }
  }

  const data = obj(outer.value)
  if (!data) {
    return { state: 'error', value: EMPTY, message: '返回数据不是对象' }
  }

  const items: ModView[] = []
  for (const item of list(data, 'items', 'Items')) {
    const m = normalizeMod(item)
    if (m) items.push(m)
  }

  const conflicts: ConflictView[] = []
  for (const item of list(data, 'conflicts', 'Conflicts')) {
    const c = normalizeConflict(item)
    if (c) conflicts.push(c)
  }

  let library: ModIndex | undefined
  const lib = obj(data.library)
  if (lib && typeof lib.revision === 'string' && lib.revision && Array.isArray(lib.groups) && Array.isArray(lib.presets)) {
    library = {
      revision: lib.revision, undo: lib.undo === true, skipped: Number(lib.skipped) || 0,
      groups: lib.groups.filter(g => g && typeof g.path === 'string' && typeof g.name === 'string'),
      presets: lib.presets.filter(p => p && typeof p.name === 'string'),
    }
  }
  return { state: 'ok', value: { items, conflicts, ...(library ? { library } : {}) }, message: outer.message }
}

/**
 * 已禁用的 MOD 数量。
 *
 * 页面用它算汇总；单独成函数而不是写在模板里，是为了让"禁用 = 目录名带
 * DISABLED 前缀 = enabled 为 false"这条语义只有一个出处。
 * 长度与它之差就是已启用数，不再另写一个对称函数。
 */
export function modCountDisabled(m: ModsData): number {
  let n = 0
  for (const item of m.items) {
    if (item.enabled === false) n++
  }
  return n
}
