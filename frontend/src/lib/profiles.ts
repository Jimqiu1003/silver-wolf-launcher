// Profile 视图的类型与归一。
//
// 后端形状（internal/uiview/profiles.go，P3 起带 camelCase json tag）：
//
//	ProfilesView = Field[ProfilesData]
//	ProfilesData  { profiles []ProfileView, active Field[ProfileView] }
//	ProfileView   { id, name, isActive, createdAt }
//
// 两层都有四态，且**语义不同**，不能合并判断：
//   · 外层 state 说明"Profile 列表读没读到"（库打不开 → error）；
//   · active 层说明"当前有没有激活的 Profile"（一个都没建 → value 是零值结构体，
//     必须当"没有"，不能当成一个名字为空、id 为空的 Profile 条目渲染出来）。
//
// 这个区别是本项目反复踩的同一个坑：把"读不到"当成"没有"。
import { pickField, type Field } from './view'

export type ProfileEntry = {
  snapshot?: { server: string; client: string; version: string; mods: boolean; enabled: string[] | null; total: number; changed: boolean } | null
  id: string
  name: string
  isActive: boolean
  createdAt: string
}

export type ProfilesData = {
  profiles: ProfileEntry[]
  /** 没有激活 Profile 时 value 为 null（零值结构体已在此层折成 null）。 */
  active: Field<ProfileEntry | null>
}

/**
 * value 允许为 null：`state !== 'ok'`（库打不开、还没配置）时没有数据可言。
 * 不用空 ProfilesData 顶替，是因为"空数组"在界面上会渲染成"你还没有 Profile"，
 * 而真相是"读不到"——两者对用户的意思完全不同。
 */
export type ProfilesView = Field<ProfilesData | null>

const EMPTY_ENTRY: ProfileEntry = { id: '', name: '', isActive: false, createdAt: '' }

function normalizeEntry(raw: unknown): ProfileEntry | null {
  if (!raw || typeof raw !== 'object') return null
  const r = raw as Record<string, unknown>
  const id = typeof r.id === 'string' ? r.id : ''
  // 空 id 是 Go 零值 T{}，代表"没有激活的 Profile"，不是一条数据。
  if (id === '') return null
  return {
    id,
    ...(r.snapshot !== undefined ? { snapshot: r.snapshot as ProfileEntry['snapshot'] } : {}),
    name: typeof r.name === 'string' ? r.name : '',
    isActive: r.isActive === true,
    createdAt: typeof r.createdAt === 'string' ? r.createdAt : '',
  }
}

/**
 * 把后端原始返回归一成 ProfilesView。
 *
 * 传 null/undefined（绑定缺失）时返回 unavailable，而不是空列表——
 * 界面该说"读不到"，不是"你还没有 Profile"。
 */
export function parseProfiles(raw: unknown): ProfilesView {
  const outer = pickField<ProfilesData | null>(raw, null)
  if (outer.state !== 'ok') {
    return { state: outer.state, value: null, message: outer.message }
  }

  const data = outer.value
  if (!data || typeof data !== 'object') {
    return { state: 'error', value: null, message: '返回数据不是对象' }
  }
  const d = data as Record<string, unknown>
  const list = Array.isArray(d.profiles) ? d.profiles : []

  const profiles: ProfileEntry[] = []
  for (const item of list) {
    const e = normalizeEntry(item)
    if (e) profiles.push(e)
  }

  const activeField = pickField<unknown>(d.active, EMPTY_ENTRY)
  const activeEntry = activeField.state === 'ok' ? normalizeEntry(activeField.value) : null

  return {
    state: 'ok',
    value: {
      profiles,
      active: {
        state: activeField.state === 'ok' ? (activeEntry ? 'ok' : 'unavailable') : activeField.state,
        value: activeEntry,
        message: activeEntry ? activeField.message : activeField.message || '没有激活的 Profile',
      },
    },
    message: outer.message,
  }
}

/** 有名字才算有内容；空名字的条目会让列表出现无法辨认的行。 */
export function profileLabel(p: ProfileEntry): string {
  const n = p.name.trim()
  return n === '' ? p.id : n
}
