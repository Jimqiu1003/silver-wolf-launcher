import { api } from './api'
import { loadArtwork } from './artwork'
import type { ArtworkView, ArtworkImage, Field } from './view'

export type Poster = { id: string; name: string; url: string; focus?: number }
export type CoverSlot = 'hero' | 'card'
export type Gallery = { original: ArtworkView; posters: Poster[]; warning: string }
export type Choice = { id: string; focus: number }

const key = (game: string, slot: CoverSlot) => 'silverwolf.cover.1.' + game + '.' + slot
export const originalID = 'original'

export async function galleryFor(game: string): Promise<Gallery> {
  const originals = loadArtwork(game)
  let posters: Poster[] = [], warning = ''
  try {
    const list = await api.posters?.(game)
    if (Array.isArray(list)) posters = list.filter(p => p.id && p.name &&
      p.url.startsWith('/local-posters/' + game + '/') && !p.url.includes('..'))
  } catch {
    warning = '无法读取本地海报，已保留原封面。'
  }
  return { original: await originals, posters, warning }
}

export function getChoice(g: Gallery, slot: CoverSlot): Choice {
  const fallback = slot === 'hero' ? g.original.Hero : g.original.Card
  const game = g.original.GameID
  try {
    const saved = JSON.parse(localStorage.getItem(key(game, slot)) || 'null')
    if (saved?.id === originalID || g.posters.some(p => p.id === saved?.id)) {
      return { id:saved.id, focus: Number.isInteger(saved.focus) && saved.focus >= 0 && saved.focus <= 100 ? saved.focus : 42 }
    }
  } catch { /* 已禁用本地存储时仍可浏览 */ }
  // 自定义图优先。没有单独设置卡片时，让它跟随海报。
  if (fallback.state === 'ok' && !fallback.value.IsDefault && fallback.value.URI)
    return {id:originalID, focus:slot === 'hero' ? 24 : 50}
  if (slot === 'card') {
    const hero = getChoice(g, 'hero')
    if (hero.id !== originalID) return {id:hero.id,focus: g.posters.find(p=>p.id===hero.id)?.focus ?? 50}
  }
  return { id:g.posters[0]?.id ?? originalID, focus:slot === 'card' ? (g.posters[0]?.focus ?? 50) : 42 }
}

export function remember(game: string, slot: CoverSlot, choice: Choice | null): boolean {
  try {
    if (choice) localStorage.setItem(key(game, slot), JSON.stringify(choice))
    else localStorage.removeItem(key(game,slot))
    return true
  } catch { return false }
}

export function coverField(g: Gallery, slot: CoverSlot, choice = getChoice(g,slot)): Field<ArtworkImage> {
  const hit = g.posters.find(p => p.id === choice.id)
  if (!hit) return slot === 'hero' ? g.original.Hero : g.original.Card
  return {state:'ok',value:{URI:hit.url,Width:0,Height:0,IsDefault:false}}
}
