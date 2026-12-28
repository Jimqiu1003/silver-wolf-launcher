import type { ModView, ModGroup } from './view'

const names: Record<string, string> = {
  Outfit: '服装', Recolor: '配色', Animation: '动画', 'In-Game Menu': '游戏菜单', 'UI Animation': '界面动画', UI:'界面',
}
export const tagLabel = (tag: string) => Object.hasOwn(names, tag) ? names[tag] : tag
export function groupLabel(group?: ModGroup) {
  if (!group) return '根目录'
  if (group.name === 'Unassigned') return '未分配'
  if (group.name === '_Conflicts') return '待排查'
  return group.name
}
export function modTitle(item: ModView) {
  return (item.name || item.dirName).split('__').filter(Boolean).join(' · ')
}
export function matchesMod(m: ModView, g: ModGroup | undefined, query: string) {
  const d = m.detail
  const text = [modTitle(m), m.relPath, g?.name, groupLabel(g), g?.character, g?.skin, d?.notes,
    d?.author, ...d?.tags ?? [], ...d?.tags?.map(tagLabel) ?? []].join(' ').toLowerCase()
  return query.trim().toLowerCase().split(/\s+/).every(word => text.includes(word))
}
export function formatSize(bytes: number) {
  return bytes < 1024 ? bytes + ' B' : bytes < 1024 * 1024 ? (bytes/1024).toFixed(1)+' KiB' : (bytes/1024/1024).toFixed(1)+' MiB'
}
