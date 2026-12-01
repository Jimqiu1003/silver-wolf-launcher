// StateBlock 的状态类型。
//
// 单独放一个 .ts 而不是写在 <script> 里：Svelte 4 的实例脚本不允许
// `export type`（svelte-check 会报 "Modifiers cannot appear here"）。
// 抽出来之后组件与测试都能 import 同一个类型，不会漂移。

/** 六态 + ready（ready 渲染插槽内容）。 */
export type BlockState =
  | 'ready'
  | 'loading'
  | 'empty'
  | 'error'
  | 'unavailable'
  | 'partial'
  | 'unknown'

/** 每种状态的默认标题与色调。 */
export const STATE_DEFAULTS: Record<BlockState, { title: string; tone: 'none' | 'warn' | 'bad' }> = {
  ready: { title: '', tone: 'none' },
  loading: { title: '加载中', tone: 'none' },
  empty: { title: '暂无内容', tone: 'none' },
  error: { title: '出错了', tone: 'bad' },
  unavailable: { title: '当前不可用', tone: 'warn' },
  partial: { title: '部分内容不可用', tone: 'warn' },
  unknown: { title: '状态未知', tone: 'warn' },
}

/**
 * 把后端 uiview 的 FieldState 映射成界面状态。
 *
 * 存在的理由：后端只有 ok/unknown/unavailable/error 四态，
 * 界面还要区分 loading/empty/partial。这个映射是唯一的转换点，
 * 不要让每个页面自己写 switch——那一定会有人把 unknown 映射成 ready。
 */
export function fromFieldState(
  state: 'ok' | 'unknown' | 'unavailable' | 'error',
  isEmpty = false,
): BlockState {
  switch (state) {
    case 'ok':
      return isEmpty ? 'empty' : 'ready'
    case 'unknown':
      return 'unknown'
    case 'unavailable':
      return 'unavailable'
    case 'error':
      return 'error'
  }
}
