// 会话状态的展示与判定。
//
// 抽成纯函数是为了能被单测覆盖：这些判断决定「按钮能不能点」，
// 放在组件里就只能靠肉眼点一遍。

export type Phase = 'starting' | 'running' | 'cleaning' | 'failed' | 'holding'

const PHASE_LABELS: Record<string, string> = {
  starting: '正在启动',
  running: '运行中',
  cleaning: '正在收尾',
  failed: '启动失败',
  holding: '已占用',
}

export function phaseLabel(phase: string): string {
  return PHASE_LABELS[phase] ?? (phase || '未知')
}

export function modeLabel(mode: string): string {
  return mode === 'official' ? '官方服' : '私服'
}

/** 会话是否处于「不能开始新会话」的阶段。 */
export function sessionBlocksStart(session: boolean): boolean {
  return session
}

/**
 * 能否启动一次会话。
 *
 * 三条独立的拒绝条件：已有会话、游戏已在运行、以及启动前的阻断项（端口/链路/版本）。
 */
export function canStart(opts: {
  session: boolean
  game: boolean
  blockers: string[]
}): boolean {
  if (opts.session) return false
  if (opts.game) return false
  return opts.blockers.length === 0
}

/** 会话失败时的提示语气：failed 用 bad，其余用 ok。 */
export function phaseTone(phase: string): 'ok' | 'bad' {
  return phase === 'failed' ? 'bad' : 'ok'
}

/** 两个主操作各自的可用性与禁用原因。 */
export type StartGate = {
  official: boolean
  officialReason: string
  private: boolean
  privateReason: string
}

/**
 * 启动中心的闸门（P3 Dashboard 用）。
 *
 * 为什么不复用 canStart：官方模式不依赖端口/链路/版本——它只打开官方启动器，
 * 不改代理也不注入。把它和私服塞进一个布尔，界面就只能给出一个含糊的原因。
 *
 * 四态处理：`sessionPhase === 'unknown'` 表示会话状态读不出来。这时两个按钮都
 * 禁用并说明原因，**而不是**当成"没有会话"放行——那正是本项目反复踩过的坑
 * （把读不到渲染成未运行）。
 */
export function startGate(opts: {
  session: boolean
  sessionPhase?: string
  game: boolean
  blockers: string[]
}): StartGate {
  if (opts.sessionPhase === 'unknown') {
    const reason = '会话状态未知，请刷新后再试'
    return { official: false, officialReason: reason, private: false, privateReason: reason }
  }
  if (opts.session) {
    const reason = '已有会话进行中'
    return { official: false, officialReason: reason, private: false, privateReason: reason }
  }
  if (opts.game) {
    const reason = '游戏正在运行'
    return { official: false, officialReason: reason, private: false, privateReason: reason }
  }
  const privateReason = opts.blockers.length ? `启动前需要处理 ${opts.blockers.length} 项` : ''
  return { official: true, officialReason: '', private: opts.blockers.length === 0, privateReason }
}
