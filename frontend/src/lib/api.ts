import type { ProxyRow, Settings, State } from './types'
import type { ActivityView, ArtworkView, DownloadsView, GamesView, ModsView, PackagesView } from './view'
import type { ProfilesView } from './profiles'
import type { ModEdit, ModInspection } from './view'

// Wails v3 在资源服务器根上提供 /wails/runtime.js。
//
// 这个地址用数组拼出来而不是写成字面量：它只存在于 WebView 里，磁盘上没有对应文件，
// 写字面量会让 TS 报 "Cannot find module"、也会让 Rollup 尝试解析。
// 拼成变量后两者都不再静态追踪它，运行时由浏览器向资源服务器取。
const RUNTIME_URL = ['', 'wails', 'runtime.js'].join('/')

interface RuntimeModule {
  Window: { Minimise(): Promise<void>; Close(): Promise<void> }
  Dialogs: {
    OpenFile(options: {
      Title: string
      CanChooseFiles: boolean
      CanChooseDirectories: boolean
      Filters?: { DisplayName: string; Pattern: string }[]
    }): Promise<string>
  }
  Call: { ByName(name: string, ...args: unknown[]): Promise<unknown> }
}

let runtime: Promise<RuntimeModule> | null = null

// 绑定名的格式是 "<包的导入路径>.<类型>.<方法>"（见 wails v3 pkg/application/bindings.go）。
// 服务类型是 internal/app.Launcher，所以前缀就是下面这个字符串。
// 若改了 module 路径或把服务挪到别的包，这里必须同步改。
const BINDING_PREFIX = 'silver-wolf-launcher/internal/app.Launcher'

function rt(): Promise<RuntimeModule> {
  if (!runtime) {
    runtime = import(/* @vite-ignore */ RUNTIME_URL) as Promise<RuntimeModule>
  }
  return runtime
}

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const { Call } = await rt()
  return (await Call.ByName(`${BINDING_PREFIX}.${method}`, ...args)) as T
}

export interface LabStatus {
  referenceVersion?: string
  channel: string; serverVersion: string; canImport: boolean; canUpdate: boolean; launchIssue: string
  editions: { id: string; label: string; client: string; version: string; installing: boolean }[]
  server: string; version: string; line: string; dir: string; client: string; importer: string
  phase: string; message: string; serverIssue: string; clientIssue: string; modIssue: string
  gamePID: number; localConnection: boolean
  ports: { role: string; protocol: string; port: number; verified: boolean; conflict: boolean; pid: number }[] | null
}
export interface LabPlayer {
  name: string; uid: string; level: string; items: { id: string; count: string; name?: string; kind?: string }[] | null
}
export type ImporterInfo = {
  display?: {
    input: boolean|null; mute_warnings: boolean|null; manage_xxmi_dll_config: boolean|null
    clear_unknown_settings: boolean|null; input_disable_mode: string; log_level: string
  }
  name: string; version: string; launch: string; timeout: number; client: string
  gameFolder: string; root: string; mods: string; matched: boolean; suggested: boolean
  pre: boolean; post: boolean; elevated: boolean; issue: string; canManage: boolean
}
export const api = {
  importerInfo: (id: string) => call<ImporterInfo>('ImporterInfo', id),
  editMods: (id: string, revision: string, edit: ModEdit) => call<string>('EditMods', id, { ...edit, revision }),
  inspectMod: (id: string, revision: string, path: string) => call<ModInspection>('InspectMod', id, revision, path),
  openModFolder: (id: string) => call<void>('OpenModFolder', id),
  labLaunch: (id: string, channel: string, mods: boolean, seconds: number) => call<string>('LabLaunch', id, channel, mods, seconds),
  async afterLaunch(action: 'minimise' | 'close') {
    const { Window } = await rt()
    if (action === 'minimise') await Window.Minimise()
    else await Window.Close()
  },
  labStatus: (id: string) => call<LabStatus>('LabStatus', id),
  labAction: (id: string, op: string, channel = '') => call<string>('LabAction', id, op, channel),
  labPlayers: (id: string, channel = '') => call<LabPlayer[]>('LabPlayers', id, channel),
  labMods: (id: string) => call<ModsView>('LabMods', id),
  toggleLabMod: (id: string, path: string, enabled: boolean) => call<string>('ToggleLabMod', id, path, enabled),
  async browse(title: string, type: 'folder' | 'image' | 'dll' | 'zip' = 'folder') {
    const { Dialogs } = await rt()
    const filter = type === 'image' ? { DisplayName: '图片', Pattern: '*.png;*.jpg;*.jpeg;*.webp;*.gif' }
        : type === 'zip' ? { DisplayName: 'MOD 压缩包', Pattern: '*.zip' }
        : type === 'dll' ? { DisplayName: 'DLL', Pattern: '*.dll' } : null
    return Dialogs.OpenFile({
      Title: title, CanChooseFiles: !!filter, CanChooseDirectories: !filter,
      Filters: filter ? [filter] : undefined,
    })
  },
  // ── 界面视图（U6 / 0.9.5 契约）────────────────────────
  //
  // 这些方法返回带状态的值，不是裸数据：
  // 界面必须按 field.state 分支渲染，不能直接读 field.value。
  games: () => call<GamesView>('Games'),
  mods: () => call<ModsView>('Mods'),
  packages: () => call<PackagesView>('Packages'),
  // 就绪度（AppFeature → Readiness）。返回形状见 lib/readiness.ts 的 parseReadiness：
  // 后端可能加 json tag 也可能不加，解析器两种大小写都认。
  // 绑定尚未上线时调用会抛错，调用方必须按"全部 supported"处理。
  features: () => call<unknown>('Features'),

  // ── 素材与活动（P3）────────────────────────────────────
  //
  // 绑定可能还没上线（后端并行实现）。调用点必须走 lib/artwork.ts 的
  // loadArtwork / loadActivity：那里把"方法缺失"和"调用抛错"都降级成
  // unavailable Field，界面显示占位而不是崩溃或空白。
  posters: (gameId: string) => call<{ id: string; name: string; url: string; focus?: number }[]>('Posters', gameId),
  artwork: (gameId: string) => call<ArtworkView>('Artwork', gameId),
  setArtwork: (gameId: string, kind: 'hero' | 'card', srcPath: string) =>
    call<string>('SetArtwork', gameId, kind, srcPath),
  resetArtwork: (gameId: string, kind: 'hero' | 'card') => call<string>('ResetArtwork', gameId, kind),
  activity: () => call<ActivityView>('Activity'),
  downloads: () => call<DownloadsView>('Downloads'),
  pauseDownload: (id: string) => call<void>('PauseDownload', id),
  resumeDownload: (id: string) => call<void>('ResumeDownload', id),
  retryDownload: (id: string) => call<void>('RetryDownload', id),
  cancelDownload: (id: string) => call<void>('CancelDownload', id),

  // ── 管理（P4）──────────────────────────────────────────
  //
  // Profile 与 MOD 的后端在 0.9.0 就已实现（internal/app/profiles.go、
  // mods_actions.go），P4 之前没有任何前端绑定，界面无从调用。
  // 这里补齐绑定；页面逻辑在 pages/Profiles.svelte、pages/Mods.svelte。
  discoverSettings: (game: string, server: string) => call<Settings>('DiscoverSettings', game, server),
  sessionReviews: () => call<{time: string; stage: string}[]>('SessionReviews'),
  profiles: () => call<ProfilesView>('Profiles'),
  createProfile: (name: string) => call<string>('CreateProfile', name),
  activateProfile: (profileId: string) => call<string>('ActivateProfile', profileId),
  deleteProfile: (profileId: string) => call<string>('DeleteProfile', profileId),
  // relPath 是相对 SRMI\Mods 的目录名，不是绝对路径：后端只在这个根下改名。
  toggleMod: (relPath: string, enabled: boolean) =>
    call<string>('ToggleMod', relPath, enabled),

  // 组件是**应用级**资源（schema 允许 game_id 为空），首屏读本地状态，
  // 不联网。checkComponents 才是主动刷新上游版本的动作用，耗时以秒计。
  components: () => call<import('./view').ComponentsView>('Components'),

  snapshot: () => call<State>('Snapshot'),
  startPrivate: () => call<string>('StartPrivate'),
  startOfficial: () => call<string>('StartOfficial'),
  serverLog: () => call<string>('ServerLog'),
  testLocalServer: () => call<string>('TestLocalServer'),
  stopServer: () => call<string>('StopServer'),
  serverUse: (v: string) => call<string>('ServerUse', v),
  saveSettings: (s: Settings) => call<string>('SaveSettings', s),
  sessionLog: (n = 200) => call<string>('SessionLog', n),
  proxyLog: (n = 200) => call<ProxyRow[] | null>('ProxyLog', n),
  openFolder: (which: string) => call<string>('OpenFolder', which),
  checkUpdate: () => call<import('./types').UpdateStatus>('CheckUpdate'),
  checkComponents: () => call<import('./types').ComponentRow[]>('CheckComponents'),
  downloadUpdate: () => call<import('./types').UpdateProgress>('DownloadUpdate'),
  applyUpdate: () => call<import('./types').UpdateProgress>('ApplyUpdate'),
  rollbackUpdate: () => call<import('./types').UpdateProgress>('RollbackUpdate'),
  checkServerUpdate: () => call<import('./types').ServerUpdateStatus>('CheckServerUpdate'),
  installServerUpdate: () => call<import('./types').UpdateProgress>('InstallServerUpdate'),
}

/**
 * 把 Wails 抛出来的错误还原成人话。
 *
 * Wails v3 的调用失败常常不是 Error，而是一个 JSON 字符串：
 *
 *	{"message":"发送停止信号失败…: The handle is invalid.","cause":{},"kind":"RuntimeError"}
 *
 * 旧实现直接 `String(e)` 返回，于是这串 JSON 原样显示在界面上（真机截图确认）。
 * 用户看到的是 `{"message":…,"kind":…}`，既读不懂也不知道下一步做什么。
 * 这里把 message 拆出来；拆不出来就原样返回，绝不吞掉信息。
 */
export function errText(e: unknown): string {
  if (e instanceof Error) return e.message

  if (typeof e === 'string') return unwrapOrKeep(e)

  if (e && typeof e === 'object') {
    const o = e as Record<string, unknown>
    if (typeof o.message === 'string' && o.message.trim() !== '') return o.message
  }

  return String(e)
}

/** 若是 Wails 的 JSON 错误串就取 message，否则原样返回。 */
function unwrapOrKeep(s: string): string {
  const t = s.trim()
  if (!t.startsWith('{')) return s
  try {
    const o = JSON.parse(t) as Record<string, unknown>
    if (o && typeof o.message === 'string' && o.message.trim() !== '') {
      return o.message
    }
  } catch {
    // 不是合法 JSON（或者不是这个形状），保持原文——不要因为解析失败就丢消息。
  }
  return s
}




