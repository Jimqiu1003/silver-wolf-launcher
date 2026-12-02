// 组件页的数据归一与分组。
//
// 单独成模块而不是写在 <script> 里：Svelte 4 的实例脚本不允许 `export type`，
// 而且归一逻辑要能被测试单独喂数据（测试夹具与真实返回值走同一条路径）。
//
// 归一原则（见 lib/view.ts 顶部说明）：**只认 camelCase**。
// 后端 uiview 已由 json_contract_test.go 钉住 camelCase 序列化，
// 新代码不再做大小写双写，否则这层会无限膨胀。
import { pickField } from '../lib/view'
import type { ComponentEntry, ComponentsView } from '../lib/view'

function str(v: unknown): string {
  return typeof v === 'string' ? v : ''
}

/**
 * 归一单个组件行。没有 id 的条目返回 null——
 * 无法标识的东西进界面只会变成一行空白，用户还以为"就有个没名字的组件"。
 */
export function parseComponent(raw: unknown): ComponentEntry | null {
  if (!raw || typeof raw !== 'object') return null
  const o = raw as Record<string, unknown>
  const id = str(o.id)
  if (!id) return null

  return {
    id,
    name: str(o.name) || id,
    kind: str(o.kind),
    source: str(o.source),
    check: str(o.check),
    localVersion: str(o.localVersion),
    localPath: str(o.localPath),
    // 状态缺失按 unknown 处理，不按 ok：零值不是"一切正常"
    status: str(o.status) || 'unknown',
    message: str(o.message),
    note: str(o.note),
    // 为空是正常状态（还没检查过上游），保留空串，由界面显示"未检查"
    latestVersion: str(o.latestVersion),
    latestUrl: str(o.latestUrl),
  }
}

/**
 * 把后端返回值归一成四态视图。
 *
 * 关键：state 原样保留。unavailable / unknown / error 时 value 必须是空数组，
 * 界面按 state 分支渲染——**不能**因为 value 是空数组就渲染"没有组件"。
 */
export function parseComponents(raw: unknown): ComponentsView {
  const f = pickField<unknown[]>(raw, [])
  const list = Array.isArray(f.value) ? f.value : []

  const entries: ComponentEntry[] = []
  for (const item of list) {
    const entry = parseComponent(item)
    if (entry) entries.push(entry)
  }
  return { ...f, value: entries }
}

/** 分组键 → 中文名。未知键回落到原始 kind，不隐藏（新组件也该显示出来）。 */
export const KIND_LABELS: Record<string, string> = {
  self: '本程序',
  generated: '本地生成',
  external: '外部程序',
  importer: '注入器（importer）',
  hook: '注入模块（hook）',
  server: '服务端',
  game: '游戏客户端',
  other: '未分类',
}

/** 分组的固定顺序：本程序在最前，其余按依赖深度。未知组排最后。 */
const KIND_ORDER = ['self', 'generated', 'importer', 'hook', 'server', 'game', 'external', 'other']

export type ComponentGroup = {
  kind: string
  label: string
  items: ComponentEntry[]
}

/**
 * 按 kind 分组，组内保持后端给的顺序。
 *
 * 不在前端排序版本或名称：后端已经按登记表顺序给出，界面再排一次会让
 * "同一份数据两个顺序"，讨论问题时对不上号。
 */
export function groupComponents(entries: ComponentEntry[]): ComponentGroup[] {
  const byKind = new Map<string, ComponentEntry[]>()
  for (const e of entries) {
    const kind = e.kind || 'other'
    const list = byKind.get(kind)
    if (list) list.push(e)
    else byKind.set(kind, [e])
  }

  const rank = (kind: string): number => {
    const i = KIND_ORDER.indexOf(kind)
    return i < 0 ? KIND_ORDER.length : i
  }

  return [...byKind.entries()]
    .sort((a, b) => rank(a[0]) - rank(b[0]) || a[0].localeCompare(b[0]))
    .map(([kind, items]) => ({ kind, label: KIND_LABELS[kind] ?? kind, items }))
}

/** 状态 → 文字。**每个状态都必须有文字**，颜色只是辅助（无障碍要求）。 */
export const STATUS_LABELS: Record<string, string> = {
  ok: '正常',
  update: '可更新',
  unknown: '未比对',
  warning: '需注意',
  missing: '缺失',
}

export function statusLabel(status: string): string {
  return STATUS_LABELS[status] ?? (status || '未知')
}

/** 状态的色调，仅用于视觉辅助。 */
export function statusTone(status: string): 'ok' | 'warn' | 'bad' {
  if (status === 'ok') return 'ok'
  if (status === 'update' || status === 'unknown' || status === 'warning') return 'warn'
  return 'bad'
}
