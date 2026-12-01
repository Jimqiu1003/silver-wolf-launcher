import type { ProxyRow, Settings, State } from './types'
import type { ActivityView, ArtworkView, GamesView, ModsView, PackagesView } from './view'

// Wails v3 在资源服务器根上提供 /wails/runtime.js。
//
// 这个地址用数组拼出来而不是写成字面量：它只存在于 WebView 里，磁盘上没有对应文件，
// 写字面量会让 TS 报 "Cannot find module"、也会让 Rollup 尝试解析。
// 拼成变量后两者都不再静态追踪它，运行时由浏览器向资源服务器取。
const RUNTIME_URL = ['', 'wails', 'runtime.js'].join('/')

interface RuntimeModule {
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

export const api = {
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
  artwork: (gameId: string) => call<ArtworkView>('Artwork', gameId),
  setArtwork: (gameId: string, kind: string, srcPath: string) =>
    call<string>('SetArtwork', gameId, kind, srcPath),
  resetArtwork: (gameId: string, kind: string) => call<string>('ResetArtwork', gameId, kind),
  activity: () => call<ActivityView>('Activity'),

  snapshot: () => call<State>('Snapshot'),
  startPrivate: () => call<string>('StartPrivate'),
  startOfficial: () => call<string>('StartOfficial'),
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
}

export function errText(e: unknown): string {
  if (e instanceof Error) return e.message
  if (typeof e === 'string') return e
  return String(e)
}




