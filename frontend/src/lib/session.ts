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
