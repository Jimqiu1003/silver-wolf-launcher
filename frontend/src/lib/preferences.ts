import { api } from './api'

const storageKey = 'silverwolf.display-and-launch.v1'
export const scales = [90, 100, 110, 120] as const
export const waits = [15, 30, 60, 90, 120, 180] as const

const importers = new Map([['hsr','SRMI'], ['genshin','GIMI'], ['zzz','ZZMI'], ['wuwa','WWMI']])
export function importerKey(id: string) {
  return importers.get(id) ?? 'XXMI'
}

export type SettingsSection = 'general' | 'launcher' | 'importer' | 'game' | 'advanced'

export type Preferences = {
  scale: number
  contrast: boolean
  after: 'keep'|'minimise'|'close'
  games: Record<string, { seconds: number; mods: 'auto' | 'on' | 'off' }>
}

export const defaults = (): Preferences => ({ scale: 100, contrast: false, after: 'keep', games: {} })
export function loadPreferences(): Preferences {
  const value = defaults()
  try {
    const saved = JSON.parse(localStorage.getItem(storageKey) || '{}')
    if (scales.includes(saved.scale)) value.scale = saved.scale
    if (saved.after === 'minimise' || saved.after === 'close') value.after = saved.after
    value.contrast = saved.contrast === true
    for (const id of ['genshin','zzz','wuwa']) {
      const game = saved.games?.[id]
      if (game) value.games[id] = {
        seconds: waits.includes(game.seconds) ? game.seconds : 60,
        mods: game.mods === 'on' || game.mods === 'off' ? game.mods : 'auto',
      }
    }
  } catch { return defaults() }
  return value
}

export function applyDisplay(value: Preferences) {
  document.documentElement.dataset.contrast = value.contrast ? 'high' : 'standard'
  document.documentElement.style.setProperty('--ui-scale',String(value.scale / 100))
}
export function savePreferences(value: Preferences) {
  localStorage.setItem(storageKey,JSON.stringify(value))
  applyDisplay(value)
}
export function gamePreference(id: string) {
  return loadPreferences().games[id] ?? { seconds:60, mods:'auto' }
}
export function preferMods(id: string, configured: boolean) {
  if (id === 'genshin') return true
  const mode = gamePreference(id).mods
  return mode === 'on' || (mode === 'auto' && id === 'zzz' && configured)
}

// Called only after the selected client's process has actually been observed.
export async function clientStarted() {
  const after = loadPreferences().after
  if (after !== 'keep') await api.afterLaunch(after)
}
