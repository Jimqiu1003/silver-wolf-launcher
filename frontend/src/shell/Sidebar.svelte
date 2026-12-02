<script lang="ts">
  import NavIcon from './NavIcon.svelte'
  import type { NavItem, Workspace } from '../lib/nav'

  // 固定展开的侧栏。
  //
  // 为什么不做可折叠：任务书冻结"固定展开"。折叠态要么丢图标语义，
  // 要么变成 hover 才出现标签——两种都比多占 56px 更差。
  //
  // 分组是两轴模型的界面投影：全局区（应用级）在上，游戏区（适配器能力）在下，
  // 用户一眼能看出"这个入口跟着哪个东西变"。

  export let navGroups: { global: NavItem[]; game: NavItem[] } = { global: [], game: [] }
  export let activeRoute = ''
  export let onNavigate: (workspace: Workspace, id: string) => void = () => {}
  /** 底部状态：为 null 时不渲染（状态未知时不该猜）。 */
  export let status: { game: boolean; server: boolean } | null = null
  export let version = ''
</script>

<aside class="sidebar">
  <div class="brand">
    <img class="brand-mark" src="/brand-mark.png" alt="" />
    <div class="brand-type">
      <span class="brand-a">SILVER</span>
      <span class="brand-b">WOLF</span>
    </div>
  </div>

  <div class="switcher">
    <slot name="switcher" />
  </div>

  <nav class="groups" aria-label="主导航">
    {#if navGroups.global.length}
      <div class="group">
        <p class="group-label">全局</p>
        {#each navGroups.global as item (item.id)}
          <button
            class="nav-item"
            class:active={item.id === activeRoute}
            aria-current={item.id === activeRoute ? 'page' : undefined}
            on:click={() => onNavigate('global', item.id)}
          >
            <NavIcon name={item.id} />
            <span class="nav-label">{item.label}</span>
          </button>
        {/each}
      </div>
    {/if}

    {#if navGroups.game.length}
      <div class="group">
        <p class="group-label">游戏</p>
        {#each navGroups.game as item (item.id)}
          <button
            class="nav-item"
            class:active={item.id === activeRoute}
            aria-current={item.id === activeRoute ? 'page' : undefined}
            on:click={() => onNavigate('game', item.id)}
          >
            <NavIcon name={item.id} />
            <span class="nav-label">{item.label}</span>
          </button>
        {/each}
      </div>
    {/if}
  </nav>

  <div class="foot">
    {#if status}
      <div class="foot-row">
        <span class="dot" data-tone={status.game ? 'ok' : undefined} />
        <span>游戏 {status.game ? '运行中' : '未运行'}</span>
      </div>
      <div class="foot-row">
        <span class="dot" data-tone={status.server ? 'ok' : undefined} />
        <span>服务端 {status.server ? '运行中' : '未运行'}</span>
      </div>
    {/if}
    {#if version}
      <p class="foot-version mono">v{version}</p>
    {/if}
  </div>
</aside>

<style>
  .sidebar {
    display: flex;
    flex-direction: column;
    width: var(--layout-sidebar-w);
    height: 100%;
    min-height: 0;
    /* 子元素（切换器下拉、长路径）偶尔比栏宽，溢出会顶到窗口左缘露出被裁的字。 */
    overflow-x: hidden;
    padding: var(--space-6) var(--space-3) var(--space-4);
    background: var(--color-base-bg);
    border-right: 1px solid var(--color-border);
  }

  .brand {
    padding: 0 var(--space-2) var(--space-5);
  }
  /* 品牌区：方形标 + 矢量字标。
     位图锁定版在 224px 栏里头像过重、字标过细，比例不匀；改成图形当标、
     文字走矢量后，字重和字距都能按栏宽精确控制，也不会随缩放发糊。 */
  .brand {
    display: flex;
    align-items: center;
    gap: 11px;
    padding: 0 var(--space-2) var(--space-4);
  }
  .brand-mark {
    display: block;
    flex: none;
    width: 40px;
    height: 40px;
  }
  .brand-type {
    display: flex;
    flex-direction: column;
    min-width: 0;
    line-height: 1;
  }
  .brand-a {
    font-size: 10px;
    letter-spacing: 0.22em;
    color: var(--color-text-muted);
  }
  .brand-b {
    margin-top: 3px;
    font-size: 14px;
    font-weight: var(--weight-semibold);
    letter-spacing: 0.16em;
    color: var(--color-text);
  }

  /* 游戏切换器由 AppShell 传入，这里只负责位置 */
  .switcher {
    position: relative;
    padding: 0 var(--space-2) var(--space-5);
  }

  .groups {
    display: flex;
    flex-direction: column;
    gap: var(--space-5);
    overflow-y: auto;
    min-height: 0;
  }

  .group {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .group-label {
    padding: 0 var(--space-2) var(--space-2);
    font-size: var(--text-xs);
    letter-spacing: 0.14em;
    color: var(--color-text-muted);
  }

  .nav-item {
    position: relative;
    display: flex;
    align-items: center;
    gap: var(--space-3);
    width: 100%;
    padding: var(--space-2) var(--space-2);
    border: 1px solid transparent;
    border-radius: var(--radius-control);
    background: transparent;
    color: var(--color-text-secondary);
    font-size: var(--text-base);
    text-align: left;
    transition:
      background var(--duration) var(--ease),
      color var(--duration) var(--ease);
  }

  .nav-item:hover:not(.active) {
    background: var(--color-surface-hover);
    color: var(--color-text);
  }

  /* 当前项：底色 + 文本色 + 左侧细条。不用 glow、不用位移。 */
  .nav-item.active {
    background: var(--color-brand-soft);
    border-color: transparent;
    color: var(--color-text);
  }
  .nav-item.active::before {
    content: '';
    position: absolute;
    left: 0;
    top: 50%;
    width: 2px;
    height: 16px;
    transform: translateY(-50%);
    border-radius: var(--radius-pill);
    background: var(--color-brand);
  }
  .nav-item.active :global(.nav-icon) {
    color: var(--color-brand-hover);
  }

  .nav-label {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .foot {
    margin-top: auto;
    padding: var(--space-4) var(--space-2) 0;
    border-top: 1px solid var(--color-border);
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
  }
  .foot-row {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin-bottom: var(--space-1);
  }
  .foot-version {
    margin-top: var(--space-2);
    font-size: var(--text-xs);
    color: var(--color-text-muted);
  }

  /* 矮屏（≤700 高）：压缩上下留白，保证 5+8 个入口仍能一屏看完 */
  @media (max-height: 760px) {
    .sidebar {
      padding-top: var(--space-4);
      padding-bottom: var(--space-3);
    }
    .brand { padding-bottom: var(--space-3); }
    .switcher { padding-bottom: var(--space-4); }
    .groups { gap: var(--space-4); }
    .nav-item { padding: var(--space-1) var(--space-2); }
  }
</style>
