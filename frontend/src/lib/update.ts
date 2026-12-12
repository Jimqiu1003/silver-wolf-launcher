// 更新界面的状态判定。
//
// 抽成纯函数的原因：这些判断决定「按钮能不能点」，而按钮点错一次的后果是
// 替换掉正在运行的程序。放在组件里只能靠手点验证，放在这里可以逐条断言。
//
// 注意：这里只是**提示层**。真正的拦截在后端（internal/app/update.go 的
// guardDangerousFileOp 与信任根检查），前端禁用按钮不构成安全边界。

export type UpdatePhase =
  | 'idle'
  | 'available'
  | 'downloaded'
  | 'applying'
  | 'unavailable'
  | 'error'

export interface UpdateStatusLike {
  latest: string
  available: boolean
  error: string
  /** release = 有可下载发布；tag = 只有 git tag */
  channel: string
}

export interface StagedLike {
  version: string
  signed: boolean
  verified: boolean
}

export interface UpdateView {
  phase: UpdatePhase
  canDownload: boolean
  canApply: boolean
  canRollback: boolean
  /** 当前不能操作时的人话原因，可直接展示 */
  reason: string
}

export interface UpdateInput {
  status?: UpdateStatusLike
  staged?: StagedLike
  sessionActive: boolean
  sessionUnknown: boolean
  busy: boolean
  trustConfigured: boolean
}

export function deriveUpdateView(input: UpdateInput): UpdateView {
  const { status, staged, sessionActive, sessionUnknown, busy, trustConfigured } = input

  const view: UpdateView = {
    phase: 'idle',
    canDownload: false,
    canApply: false,
    canRollback: false,
    reason: '',
  }

  // 危险操作在会话运行期间一律禁止；状态未知时保守禁止。
  const sessionBlocks = sessionActive || sessionUnknown

  if (busy) {
    view.phase = 'applying'
    view.reason = '操作进行中，请等待完成'
    return view
  }

  if (sessionActive) {
    view.reason = '有游戏或服务端会话正在运行，请先结束会话'
  } else if (sessionUnknown) {
    view.reason = '无法确定会话状态，为安全起见已禁用替换与回退'
  }

  // 已落盘的包由后端单独复核，重启后在线检查缓存可能为空。
  if (staged) {
    view.phase = 'downloaded'

    // 已下载但未通过校验 / 未签名：不允许应用
    if (!staged.verified) {
      view.reason = '下载的包未通过校验，不能应用'
    } else if (!trustConfigured) {
      view.reason = '当前构建未内置发布公钥，应用更新已禁用'
    } else if (!staged.signed) {
      view.reason = '该下载未通过签名验证，不能应用'
    } else if (sessionBlocks) {
      // reason 已在上面设置
    } else {
      view.canApply = true
    }

    view.canRollback = !sessionBlocks
    return view
  }

  if (status?.error) {
    view.phase = 'error'
    view.reason = `更新检查失败：${status.error}`
    // 即使检查失败，仍然允许回退（那不需要网络）
    view.canRollback = !sessionBlocks
    return view
  }

  if (!status || !status.latest) {
    view.phase = 'idle'
    view.reason = view.reason || '尚未检查过上游版本'
    view.canRollback = !sessionBlocks
    return view
  }

  // 只有 tag 没有可下载发布：知道有新版，但没有东西可装
  if (status.available && status.channel !== 'release') {
    view.phase = 'unavailable'
    view.reason = `上游有 ${status.latest}，但该版本没有可下载的发布包`
    view.canRollback = !sessionBlocks
    return view
  }

  if (status.available) {
    view.phase = 'available'
    view.canDownload = !sessionBlocks
    view.canRollback = !sessionBlocks
    return view
  }

  view.phase = 'idle'
  view.reason = view.reason || '当前没有可用更新'
  view.canRollback = !sessionBlocks
  return view
}
