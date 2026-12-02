// 素材与活动的加载层，含**未上线降级**。
//
// 背景（P3 交付时的硬要求）：素材后端与前端并行开发，交付时绑定可能还没合进来。
// 因此这里把三种失败收敛成同一个结果——一个 unavailable 的 Field：
//   1. api 上没有这个方法（后端未合并）
//   2. 方法存在但 Wails 调用抛错（方法名没绑定、后端报错）
//   3. 返回结构不认（没有任何 Field 字段）
// 界面拿到 unavailable 就显示占位图 + 原因，不会崩、不会空白。
//
// 还有一件事：后端 Field 的字段名是 `State/Value/Message`（除非加了 json tag），
// 所以解析统一走 view.ts 的 pickField，不在页面里写两套。

import { api, errText } from './api'
import { pickField, type ActivityEntry, type ActivityView, type ArtworkImage, type ArtworkView, type Field, type FieldState } from './view'

/** 未就绪时的统一说明。界面直接展示它，用户能看懂"还没好"而不是"坏了"。 */
export const ARTWORK_PENDING = '素材服务尚未就绪'
export const ACTIVITY_PENDING = '活动服务尚未就绪'

/** 占位图：state 不可信时用它，保证 value 永远可读（URI 为空串即"没有图"）。 */
export const EMPTY_IMAGE: ArtworkImage = { URI: '', Width: 0, Height: 0, IsDefault: false }

function fieldOf<T>(state: FieldState, value: T, message?: string): Field<T> {
  return { state, value, message }
}

/** 一个"素材还没好"的视图：Hero 与 Card 都是 unavailable，附带原因。 */
export function placeholderArtwork(gameId: string, message = ARTWORK_PENDING): ArtworkView {
  return {
    GameID: gameId,
    Hero: fieldOf('unavailable', { ...EMPTY_IMAGE }, message),
    Card: fieldOf('unavailable', { ...EMPTY_IMAGE }, message),
  }
}

/** 正在加载时的视图：与 unavailable 区分开，避免"还没读到"被说成"没有"。 */
export function loadingArtwork(gameId: string): ArtworkView {
  return {
    GameID: gameId,
    Hero: fieldOf('unknown', { ...EMPTY_IMAGE }, '正在读取素材'),
    Card: fieldOf('unknown', { ...EMPTY_IMAGE }, '正在读取素材'),
  }
}

function imageOf(raw: unknown): ArtworkImage {
  if (!raw || typeof raw !== 'object') return { ...EMPTY_IMAGE }
  const o = raw as Record<string, unknown>
  const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0)
  return {
    URI: typeof (o.URI ?? o.uri) === 'string' ? ((o.URI ?? o.uri) as string) : '',
    Width: num(o.Width ?? o.width),
    Height: num(o.Height ?? o.height),
    IsDefault: (o.IsDefault ?? o.isDefault) === true,
  }
}

/** 把后端原样返回的 ArtworkView 归一成前端契约。字段名大小写都认。 */
export function normalizeArtwork(raw: unknown, gameId = ''): ArtworkView {
  if (!raw || typeof raw !== 'object') return placeholderArtwork(gameId)
  const o = raw as Record<string, unknown>

  // 既没有 Hero 也没有 Card：说明返回的不是素材视图（例如后端还没改，
  // 或者传回来的是另一个 Field）。这种情况按"服务未就绪"处理，
  // 而不是渲染两个没有原因的 unknown。
  const hasSlots = 'Hero' in o || 'hero' in o || 'Card' in o || 'card' in o
  if (!hasSlots) return placeholderArtwork(gameId)

  const id = (o.GameID ?? o.gameId ?? o.gameID ?? gameId) as string
  const hero = pickField<ArtworkImage>(o.Hero ?? o.hero, { ...EMPTY_IMAGE })
  const card = pickField<ArtworkImage>(o.Card ?? o.card, { ...EMPTY_IMAGE })
  return {
    GameID: typeof id === 'string' && id ? id : gameId,
    Hero: { ...hero, value: imageOf(hero.value) },
    Card: { ...card, value: imageOf(card.value) },
  }
}

/**
 * 读取某游戏的素材。**任何失败都降级**，不抛错。
 *
 * 返回的 GameID 一定等于入参，调用方可以用它判断"结果是不是当前游戏的"
 * （切换游戏时后返回的旧请求不该覆盖新游戏的图）。
 */
export async function loadArtwork(gameId: string): Promise<ArtworkView> {
  if (!gameId) return placeholderArtwork('', '还没有选择游戏')
  const fn = (api as { artwork?: (id: string) => Promise<unknown> }).artwork
  if (typeof fn !== 'function') return placeholderArtwork(gameId)
  try {
    return normalizeArtwork(await fn(gameId), gameId)
  } catch (e) {
    // 带上后端原文：绑定没上线的错误信息本身就能说明问题
    return placeholderArtwork(gameId, `${ARTWORK_PENDING}：${errText(e)}`)
  }
}

/**
 * 单条活动记录的归一。
 *
 * 后端（internal/uiview/downloads.go）的 ActivityEntry 带 camelCase tag，
 * 线上真实键是 id / kindLabel / detail / resultLabel / createdAt。
 *
 * 【为什么必须有这一层】P3 交付时 ActivityEntry 的 TS 类型写成了 PascalCase，
 * normalizeActivity 又只包了外层 Field、没有逐字段归一。结果是：活动为空时
 * 一切正常，一旦有真实记录就渲染成 "undefined"——字段名对不上，读到的全是
 * undefined。这个缺陷直到游戏真的跑起来、库里真有记录才暴露。
 *
 * 同时兼容 PascalCase 输入：与服务其它归一函数（pickField、imageOf）一致，
 * 让测试夹具与真实返回值都能走同一条路径。
 */
function activityEntryOf(raw: unknown): ActivityEntry | null {
  if (!raw || typeof raw !== 'object') return null
  const o = raw as Record<string, unknown>
  const str = (...keys: string[]): string => {
    for (const k of keys) {
      const v = o[k]
      if (typeof v === 'string') return v
    }
    return ''
  }
  const entry: ActivityEntry = {
    id: str('id', 'ID'),
    kind: str('kind', 'Kind'),
    kindLabel: str('kindLabel', 'KindLabel'),
    gameId: str('gameId', 'GameID'),
    detail: str('detail', 'Detail'),
    result: str('result', 'Result'),
    resultLabel: str('resultLabel', 'ResultLabel'),
    createdAt: str('createdAt', 'CreatedAt'),
  }
  // 连 id 都没有的条目无法作为列表 key，也无法定位，丢弃而不是渲染空行。
  return entry.id === '' && entry.kind === '' ? null : entry
}

/** 把后端原样返回的 ActivityView 归一。 */
export function normalizeActivity(raw: unknown): ActivityView {
  const field = pickField<unknown[]>(raw, [])
  const list = Array.isArray(field.value) ? field.value : []
  const value: ActivityEntry[] = []
  for (const item of list) {
    const e = activityEntryOf(item)
    if (e) value.push(e)
  }
  return { ...field, value }
}

/**
 * 读取操作历史。失败降级成"没有记录 + 原因"，界面按空态渲染。
 *
 * 后端对空历史的返回是 unavailable（"还没有操作记录"），那是正常状态；
 * 这里不把它改写成 error，只保证数组存在。
 */
export async function loadActivity(): Promise<ActivityView> {
  const fn = (api as { activity?: () => Promise<unknown> }).activity
  if (typeof fn !== 'function') return { state: 'unavailable', value: [], message: ACTIVITY_PENDING }
  try {
    return normalizeActivity(await fn())
  } catch (e) {
    return { state: 'unavailable', value: [], message: `${ACTIVITY_PENDING}：${errText(e)}` }
  }
}
