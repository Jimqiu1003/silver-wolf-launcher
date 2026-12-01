// 就绪度解析：把后端 Features() 的返回解析成前端门控用的表。
//
// 设计依据：docs/0.9.5/CAPABILITY-ARCHITECTURE-ADR.md 决策四
//
// 两条不能妥协的规则：
//   1. **缺省 {} 视为全部 supported。** 绑定还没上线时不该误藏入口；
//      前端也**不允许**硬编码一份就绪度表当真相源——那会与后端漂移，
//      而漂移的后果是"后端做了、前端不给入口"或反过来的空壳页面。
//   2. 只有 `state === 'ok'` 的返回才被信任。这与 uiview.Field 的语义一致：
//      读不到就是读不到，不能把零值当真实值。
//
// 字段名大小写两种都兼容：Go 侧可能加 json tag（小写），也可能直接用导出字段名（首字母大写）。

import type { AppFeature, Readiness } from './nav'

/** 五个合法就绪度值（前端拼写）。 */
const READINESS_BY_KEY: Record<string, Readiness> = {
  supported: 'supported',
  notconfigured: 'not-configured',
  unavailable: 'unavailable',
  unsupported: 'unsupported',
  notimplemented: 'not-implemented',
}

/** 全部应用级功能标识。用于过滤后端可能多给的未知项。 */
export const APP_FEATURES: readonly AppFeature[] = [
  'library',
  'downloads',
  'updates',
  'activity',
  'search',
  'logs',
  'settings',
  'components',
  'packages',
]

export function isAppFeature(value: unknown): value is AppFeature {
  return typeof value === 'string' && (APP_FEATURES as readonly string[]).includes(value)
}

/**
 * 把后端写法归一成前端写法。
 *
 * Go 常量常见写法是 `Supported` / `NotImplemented`，也可能被序列化成
 * `not_implemented`、`not-implemented`、`not configured`。
 * 全部按"去掉分隔符后小写比对"处理，避免因为写法差异静默丢掉整条记录。
 */
export function normalizeReadiness(raw: unknown): Readiness | null {
  if (typeof raw !== 'string') return null
  const key = raw.toLowerCase().replace(/[\s_-]/g, '')
  return READINESS_BY_KEY[key] ?? null
}

/** 按候选字段名取值，兼容 PascalCase / camelCase / snake_case。 */
function pick(obj: Record<string, unknown>, ...keys: string[]): unknown {
  for (const key of keys) {
    if (key in obj) return obj[key]
  }
  return undefined
}

/**
 * 解析 FeaturesView。
 *
 * 任何无法识别的部分都被跳过，而不是抛错：就绪度是**门控**数据，
 * 解析失败的正确表现是"不隐藏任何入口"，不是"整站报错"。
 */
export function parseReadiness(view: unknown): Partial<Record<AppFeature, Readiness>> {
  const out: Partial<Record<AppFeature, Readiness>> = {}
  if (!view || typeof view !== 'object') return out

  const wrapper = view as Record<string, unknown>
  const state = pick(wrapper, 'state', 'State')
  // 非 ok：整表不可信 → 返回 {}（等价于全部 supported）
  if (typeof state === 'string' && state !== 'ok') return out

  const list = pick(wrapper, 'value', 'Value')
  if (!Array.isArray(list)) return out

  for (const raw of list) {
    if (!raw || typeof raw !== 'object') continue
    const row = raw as Record<string, unknown>

    const feature = pick(row, 'Feature', 'feature', 'feature_id', 'featureId')
    if (!isAppFeature(feature)) continue

    const readiness = normalizeReadiness(pick(row, 'Readiness', 'readiness'))
    if (!readiness) continue

    out[feature] = readiness
  }

  return out
}
