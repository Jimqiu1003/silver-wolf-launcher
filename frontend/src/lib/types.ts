// 与 Go 侧 internal/app 的 JSON 结构一一对应。

export interface Component {
  path: string
  version: string
  ready: boolean
  note: string
}

export interface ServerRow {
  name: string
  path: string
  declared: string
  httpPort: number
  gamePort: number
  database: string
  current: boolean
}

export interface Chain {
  caPath: string
  hookDLL: string
  srmiDir: string
  modsEnabled: boolean
  modCount: number
  ready: boolean
  problem: string
}

export interface Ports {
  httpPort: number
  gamePort: number
  httpOpen: boolean
  gameOpen: boolean
  mismatch: boolean
  mismatchMsg: string
  httpOwner: number
  gameOwner: number
  ownerMsg: string
}

export interface Net {
  notes: string[] | null
  tunnelUp: boolean
  proxyUnknown?: boolean
  proxyOn: boolean
  proxyAddr: string
  loopbackOnly: boolean
  loopbackMsg: string
}

export interface Running {
  connection?: { stage: string; message: string; checkedAt: string; confirmed: boolean; sampled?: boolean; proxyOn?: boolean; proxyObserved?: boolean; reused?: boolean }
  game: boolean
  server: boolean
  session: boolean
  gamePid: number
  srvPid: number
  sessionMode: string
  sessionPhase: string
  sessionPid: number
  launchedClient?: boolean
  sessionMsg: string
}

export interface Settings {
  gamePath: string
  serverPath: string
  httpPort: number
  gamePort: number
  caPath: string
  hookDLL: string
  proxyPort: number
  srmiDir: string
  enableMods: boolean
}

export interface ServerRun {
  running: boolean
  pid: number
  exe: string
  dir: string
  version: string
  mismatch: boolean
  message: string
}

export interface ComponentRow {
  id: string
  name: string
  kind: string
  source: string
  check: string
  localVersion: string
  localPath: string
  status: string
  message: string
  note: string
  latestVersion: string
  latestUrl: string
}

export interface UpdateProgress {
  version: string
  stage: string
  message: string
}

export interface UpdateStatus {
  checkedAt: string
  channel: string
  current: string
  latest: string
  available: boolean
  url: string
  notes: string
  error: string
}

export interface ServerUpdateStatus {
  checkedAt: string
  current: string
  latest: string
  tag: string
  available: boolean
  installed: boolean
  url: string
  notes: string
  published: string
  assetName: string
  assetUrl: string
  size: number
  sha256: string
  error: string
}

export interface State {
  firstRun?: boolean
  version: string
  officialIssue?: string
  client: Component
  server: Component
  declared: string
  compatible: boolean
  compatMsg: string
  servers: ServerRow[] | null
  chain: Chain
  ports: Ports
  net: Net
  running: Running
  serverRun: ServerRun
  components: ComponentRow[]
  update: UpdateStatus
  updateTrustConfigured: boolean
  /** 已下载待应用的版本；没有时后端省略该字段 */
  updateStaged?: { version: string; signed: boolean; verified: boolean }
  /** 仅下载/校验进行中存在；stage 为 downloading 或 verifying */
  updateDownload?: { stage: string; done: number; total: number }
  /** 程序旁是否存在上一版备份（决定要不要显示回退入口） */
  canRollback: boolean
  /** 服务端正式服更新状态：快照里只读缓存，不联网；未检查过时 latest 为空 */
  serverUpdate?: ServerUpdateStatus
  /** 仅服务端更新下载/解压进行中存在 */
  serverUpdateDownload?: { stage: string; done: number; total: number }
  config: Settings
}

export interface ProxyRow {
  t?: string
  method?: string
  host?: string
  sni?: string
  route?: string
  upstream?: string
  tls?: string
  status?: number
  bytes?: number
  dur_ms?: number
}








