<script lang="ts">
  import { STATE_DEFAULTS, type BlockState } from './state-block'
  // 六态的统一样式出口。
  //
  // 为什么要有这个组件：0.9.5 的 13 个页面都需要"加载 / 空 / 错误 / 不可用 /
  // 部分可用 / 未知"六种状态，如果每页各写一套，视觉会必然不一致，
  // 而且最容易漏掉的是最后两种——那两种恰恰是本项目踩过坑的地方。
  //
  // 设计依据：docs/0.9.5-UI-INFORMATION-ARCHITECTURE.md §4
  //
  // 状态与后端 internal/uiview 的 Field.State 对齐：
  //   ok → ready（渲染插槽内容）
  //   unknown / unavailable / error 一一对应
  //   loading / empty / partial 是纯界面态


  export let state: BlockState = 'ready'
  /** 主标题。缺省时按状态给默认文案，避免出现空白区块。 */
  export let title = ''
  /** 说明文字。错误态应放后端原文，不要替换成"操作失败"。 */
  export let message = ''
  /** 操作按钮文案。为空则不渲染按钮。 */
  export let actionLabel = ''
  /** 操作回调。 */
  export let onAction: (() => void) | null = null

  // 默认标题按状态给，避免每个调用点都重复写一遍
  $: shownTitle = title || STATE_DEFAULTS[state].title
  $: tone = STATE_DEFAULTS[state].tone
  // 错误用 alert，其余用 status：
  // 错误必须被读屏软件立即播报，而加载完成不需要打断用户。
  $: role = state === 'error' ? 'alert' : 'status'
</script>

{#if state === 'ready'}
  <slot />
{:else}
  <div class="state-block" data-state={state} {role} aria-live={state === 'loading' ? 'polite' : 'off'}>
    {#if state === 'loading'}
      <span class="spinner" aria-hidden="true"></span>
    {:else if tone !== 'none'}
      <span class="mark" data-tone={tone} aria-hidden="true"></span>
    {/if}

    <div class="body">
      <p class="title">{shownTitle}</p>
      {#if message}<p class="message">{message}</p>{/if}
    </div>

    {#if actionLabel && onAction}
      <button class="quiet action" on:click={onAction}>{actionLabel}</button>
    {/if}
  </div>
{/if}

<style>
  .state-block {
    display: flex;
    align-items: flex-start;
    gap: var(--space-3);
    padding: var(--space-4);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-card);
    background: var(--color-base-bg);
    color: var(--color-text-secondary);
  }

  /* 错误与不可用需要视觉上区分开：
     前者是"坏了"，后者是"现在不行"，用户要做的事不同。 */
  .state-block[data-state='error'] {
    border-color: var(--color-danger-border);
    background: var(--color-danger-soft);
  }
  .state-block[data-state='unavailable'],
  .state-block[data-state='partial'],
  .state-block[data-state='unknown'],
  .state-block[data-state='not-implemented'] {
    border-color: var(--color-warning-border);
    background: var(--color-warning-soft);
  }

  .body { flex: 1; min-width: 0; }

  .title {
    font-size: var(--text-base);
    font-weight: var(--weight-medium);
    color: var(--color-text);
  }

  .message {
    margin-top: var(--space-1);
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
    white-space: pre-wrap;
    word-break: break-word;
  }

  .mark {
    width: 8px;
    height: 8px;
    margin-top: 7px;
    border-radius: var(--radius-pill);
    flex: none;
  }
  .mark[data-tone='bad'] { background: var(--color-danger); }
  .mark[data-tone='warn'] { background: var(--color-warning); }

  .spinner {
    width: 12px;
    height: 12px;
    margin-top: 5px;
    border-radius: var(--radius-pill);
    border: 2px solid var(--color-border-strong);
    border-top-color: var(--color-brand);
    animation: spin 720ms linear infinite;
    flex: none;
  }

  @keyframes spin {
    to { transform: rotate(360deg); }
  }

  /* 尊重系统设置：不做动画 */
  @media (prefers-reduced-motion: reduce) {
    .spinner { animation: none; border-top-color: var(--color-border-strong); }
  }

  .action { flex: none; align-self: center; }
</style>

