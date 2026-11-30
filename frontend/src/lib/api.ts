import type { ProxyRow, Settings, State } from './types'

// Wails v3 在资源服务器根上提供 /wails/runtime.js。
// 用运行时动态 import 而不是静态 import：静态 import 会让 Vite 在构建期
// 尝试解析这个只存在于 WebView 里的路径。@vite-ignore 让它原样保留。
let runtime: Promise<{ Call: { ByName(name: string, ...args: unknown[]): Promise<unknown> } }> | null = null

// 绑定名的格式是 "<包的导入路径>.<类型>.<方法>"（见 wails v3 pkg/application/bindings.go）。
// 服务类型是 internal/app.Launcher，所以前缀就是下面这个字符串。
// 若改了 module 路径或把服务挪到别的包，这里必须同步改。
const BINDING_PREFIX = 'silver-wolf-launcher/internal/app.Launcher'

function rt() {
  if (!runtime) {
    runtime = import(/* @vite-ignore */ '/wails/runtime.js') as Promise<{
      Call: { ByName(name: string, ...args: unknown[]): Promise<unknown> }
    }>
  }
  return runtime
}

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const { Call } = await rt()
  return (await Call.ByName(`${BINDING_PREFIX}.${method}`, ...args)) as T
}

export const api = {
  snapshot: () => call<State>('Snapshot'),
  startPrivate: () => call<string>('StartPrivate'),
  startOfficial: () => call<string>('StartOfficial'),
  stopServer: () => call<string>('StopServer'),
  serverUse: (v: string) => call<string>('ServerUse', v),
  saveSettings: (s: Settings) => call<string>('SaveSettings', s),
  sessionLog: (n = 200) => call<string>('SessionLog', n),
  proxyLog: (n = 200) => call<ProxyRow[] | null>('ProxyLog', n),
  openFolder: (which: string) => call<string>('OpenFolder', which),
}

export function errText(e: unknown): string {
  if (e instanceof Error) return e.message
  if (typeof e === 'string') return e
  return String(e)
}
