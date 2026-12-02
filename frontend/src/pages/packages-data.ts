// 包页的数据归一与判定文案。
//
// 与组件页的分工：包看的是「版本决策」（本地 vs 上游最新，用户跳过过没有），
// 组件看的是「实况」（装没装、路径在不在）。两者后端各自给结论，
// 前端只做搬运与翻译，不重算版本——重算就会出现「界面与后端不一致」。
import { pickField } from '../lib/view'
import type { PackagesView, PackageView } from '../lib/view'

function str(v: unknown): string {
  return typeof v === 'string' ? v : ''
}

export function parsePackage(raw: unknown): PackageView | null {
  if (!raw || typeof raw !== 'object') return null
  const o = raw as Record<string, unknown>
  const key = str(o.key)
  if (!key) return null

  return {
    key,
    name: str(o.name) || key,
    // 空 verdict 收敛成 unknown：空字符串不是"没问题"
    verdict: str(o.verdict) || 'unknown',
    message: str(o.message),
    prompt: o.prompt === true,
    latest: str(o.latest),
    deployed: str(o.deployed),
    skipped: str(o.skipped),
  }
}

export function parsePackages(raw: unknown): PackagesView {
  const f = pickField<unknown[]>(raw, [])
  const list = Array.isArray(f.value) ? f.value : []

  const rows: PackageView[] = []
  for (const item of list) {
    const row = parsePackage(item)
    if (row) rows.push(row)
  }
  return { ...f, value: rows }
}

/**
 * verdict → 中文可读文案。
 *
 * 后端只给英文枚举（current / update-available / skipped / not-installed / unknown），
 * 直接展示会让用户看到 "update-available" 这种机器话。翻译放在这一处，
 * 页面与测试共用，不会出现两套说法。
 */
export const VERDICT_LABELS: Record<string, string> = {
  current: '已是最新',
  'update-available': '可更新',
  skipped: '你主动跳过了该版本',
  'not-installed': '未安装',
  unknown: '状态未知',
}

export function verdictLabel(verdict: string): string {
  return VERDICT_LABELS[verdict] ?? (verdict || '状态未知')
}

/**
 * 哪些 verdict 属于「需要用户处理」。
 *
 * skipped 明确**不在**其中：那是用户自己的决定，不是待办事项。
 * 把它当错误渲染会让用户反复去"修"一个他有意为之的状态。
 */
export function verdictTone(verdict: string): 'ok' | 'warn' | 'muted' | 'bad' {
  switch (verdict) {
    case 'current':
      return 'ok'
    case 'update-available':
      return 'warn'
    case 'skipped':
      return 'muted'
    case 'not-installed':
      return 'bad'
    default:
      return 'muted'
  }
}
