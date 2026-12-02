<script lang="ts">
  import StateBlock from '../components/StateBlock.svelte'
  import type { GameEntry } from '../lib/view'

  // 游戏切换器：卡片式弹层。
  //
  // 两条要求来自任务书：
  //   1. 列表来自 api.games()，由 App 取一次后传进来（不在弹层里再取一遍，
  //      避免两份数据源在切换瞬间不一致）。
  //   2. **没有素材时用纯色块 + 游戏名首字，不能空白。** 空白的卡片位比
  //      "一个不那么精确的首字块"糟得多——后者至少还认得出是哪个游戏。
  //
  // 切换只调用 onSelect，由 App 走 workspace 的纯状态变更：
  // 这里**不碰**任何启动/停止接口（任务书硬要求）。

  export let games: GameEntry[] | null = null
  export let activeGameId: string | null = null
  export let loading = false
  /** games 为 null 时的原因（后端原文），不要替换成"操作失败"。 */
  export let message = ''
  export let onSelect: (id: string) => void = () => {}

  let open = false

  $: current = games?.find((g) => g.id === activeGameId) ?? null
  // "读不到"和"没有"必须分开说：把读不到渲染成"没有游戏"是本项目反复踩过的坑
  // （见 lib/view.ts 的注释），用户会以为游戏被删了而不是后端连不上。
  $: currentName =
    current?.name ??
    (loading
      ? '正在读取游戏'
      : games === null
        ? '读不到游戏'
        : games.length
          ? '选择游戏'
          : '没有游戏')

  /** 首字：取第一个非空白字符，汉字取原字，拉丁字母转大写。 */
  function initial(name: string): string {
    const text = name.trim()
    return text ? text.slice(0, 1).toUpperCase() : '?'
  }

  function choose(id: string) {
    open = false
    if (id !== activeGameId) onSelect(id)
  }
</script>

<div class="switcher">
  <button
    class="trigger"
    aria-expanded={open}
    aria-controls="game-switcher-popover"
    on:click={() => (open = !open)}
  >
    <span class="badge" aria-hidden="true">{initial(current?.name ?? '')}</span>
    <span class="trigger-name">{currentName}</span>
    <svg
      class="chevron"
      width="14"
      height="14"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.8"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M7 10l5 5 5-5" />
    </svg>
  </button>

  {#if open}
    <button class="scrim" aria-label="关闭游戏列表" on:click={() => (open = false)} />
    <div class="popover" id="game-switcher-popover">
      <p class="popover-title">切换游戏</p>

      {#if loading}
        <StateBlock state="loading" title="正在读取游戏列表" />
      {:else if games === null}
        <StateBlock state="unknown" title="读不到游戏列表" message={message} />
      {:else if games.length === 0}
        <StateBlock state="empty" title="还没有添加游戏" message="添加游戏将在 P3 实现。" />
      {:else}
        <div class="cards">
          {#each games as game (game.id)}
            <button
              class="card"
              class:active={game.id === activeGameId}
              aria-current={game.id === activeGameId ? 'true' : undefined}
              on:click={() => choose(game.id)}
            >
              <span class="badge card-badge" aria-hidden="true">{initial(game.name)}</span>
              <span class="card-text">
                <span class="card-name">{game.name}</span>
                <span class="card-id mono">{game.id}</span>
              </span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
</div>

<style>
  .switcher {
    position: relative;
  }

  .trigger {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    width: 100%;
    padding: var(--space-2);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-control);
    background: var(--color-surface);
    text-align: left;
  }
  .trigger:hover:not(:disabled) {
    border-color: var(--color-border-strong);
    background: var(--color-elevated);
  }

  .trigger-name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-base);
    color: var(--color-text);
  }

  .chevron {
    flex: none;
    color: var(--color-text-muted);
  }

  /* 纯色块 + 首字：没有封面图时的兜底，不用渐变、不用新色相 */
  .badge {
    display: grid;
    place-items: center;
    flex: none;
    width: 26px;
    height: 26px;
    border-radius: var(--radius-control);
    border: 1px solid var(--color-border);
    background: var(--color-elevated);
    color: var(--color-text-secondary);
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
  }

  .scrim {
    position: fixed;
    inset: 0;
    z-index: calc(var(--z-popover) - 1);
    padding: 0;
    border: 0;
    border-radius: 0;
    background: var(--color-scrim);
    cursor: default;
  }
  .scrim:hover:not(:disabled) {
    background: var(--color-scrim);
    border: 0;
  }

  .popover {
    position: absolute;
    top: calc(100% + var(--space-2));
    left: 0;
    z-index: var(--z-popover);
    /* 比侧栏宽：错误原文与游戏名不该被挤成一条窄柱 */
    width: 320px;
    max-width: calc(100vw - var(--layout-sidebar-w) - var(--space-8));
    max-height: 420px;
    overflow-y: auto;
    padding: var(--space-3);
    border: 1px solid var(--color-border-strong);
    border-radius: var(--radius-card);
    background: var(--color-base-bg);
    box-shadow: 0 16px 40px var(--color-scrim);
  }

  .popover-title {
    padding: 0 var(--space-1) var(--space-2);
    font-size: var(--text-xs);
    letter-spacing: 0.12em;
    color: var(--color-text-muted);
  }

  .cards {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }

  .card {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    width: 100%;
    padding: var(--space-2);
    border: 1px solid transparent;
    border-radius: var(--radius-control);
    background: transparent;
    text-align: left;
  }
  .card:hover:not(.active) {
    background: var(--color-surface-hover);
    border-color: transparent;
  }
  .card.active {
    background: var(--color-brand-soft);
    border-color: var(--color-border-brand);
  }

  .card-badge {
    width: 30px;
    height: 30px;
  }
  .card.active .card-badge {
    background: var(--color-brand);
    border-color: var(--color-brand);
    color: var(--color-app-bg);
  }

  .card-text {
    display: flex;
    flex-direction: column;
    gap: 1px;
    min-width: 0;
  }
  .card-name {
    font-size: var(--text-base);
    color: var(--color-text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .card-id {
    font-size: var(--text-xs);
    color: var(--color-text-muted);
  }

  @media (prefers-reduced-motion: reduce) {
    .trigger,
    .card { transition: none; }
  }
</style>
