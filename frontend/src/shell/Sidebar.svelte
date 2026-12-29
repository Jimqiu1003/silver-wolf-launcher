<script lang="ts">
  import NavIcon from './NavIcon.svelte'
  import type { NavItem, Workspace } from '../lib/nav'

  export let navGroups: { global: NavItem[]; game: NavItem[] } = { global: [], game: [] }
  export let activeRoute = ''
  export let onNavigate: (workspace: Workspace, id: string) => void = () => {}
  /** 仅显示游戏或服务端正在运行的全局提示。 */
  export let status: { game: boolean; server: boolean } | null = null
  export let version = ''

  $: runningLabel = status?.game && status?.server ? '游戏和服务端运行中' : status?.game ? '游戏运行中' : '服务端运行中'
  $: globalItems = navGroups.global.filter((item) => !item.topbar)
</script>

<div class="mast"><div class="bar">
  <div class="brand" title={version ? "Silver Wolf · v" + version : "Silver Wolf"}>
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
    {#if navGroups.game.length}
      <div class="group pages" role="group" aria-label="游戏">
        {#each navGroups.game as item (item.id)}
          <button
            class="nav-item" title={item.label}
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
    {#if globalItems.length}
      <div class="group utilities" role="group" aria-label="全局">
        {#each globalItems as item (item.id)}
          <button
            class="nav-item" title={item.label}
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

  </nav>

  <div class="foot">
    {#if status?.game || status?.server}
      <div class="foot-row" role="status" title={runningLabel}>
        <span class="dot" data-tone="ok" />
        <span class="running">{runningLabel}</span>
      </div>
    {/if}
    {#if version}
      <p class="foot-version mono">v{version}</p>
    {/if}
  </div>
  <div class="tools"><slot name="tools" /></div>
</div></div>


<style>
  .mast { padding-inline:var(--layout-pad-x); border-bottom:1px solid var(--line); container:mast / inline-size;
    position:relative; z-index:var(--z-popover); background:var(--bg); }
  .bar,.brand,.groups,.group,.foot,.foot-row,.nav-item,.tools {display:flex;align-items:center;}
  .bar {max-width:var(--layout-content-max);margin:auto;gap:clamp(12px,1.7vw,28px);min-height:var(--layout-topbar-h);}
  .brand {gap:9px;flex:none;}
  .brand-mark {width:34px;height:34px;border-radius:9px;}
  .brand-type {display:grid;line-height:1.25;}
  .brand-a {font-size:10px;letter-spacing:.19em;color:var(--muted);}
  .brand-b {font-size:13px;letter-spacing:.14em;font-weight:700;}
  .switcher {width:clamp(136px,14vw,176px);min-width:0;}
  .groups {flex:1;min-width:0;justify-content:space-between;gap:12px;}
  .group {gap:4px;}
  .nav-item {
    position:relative;gap:7px;justify-content:center;white-space:nowrap;
    padding:0 13px;min-height:42px;background:transparent;border:0;
    color:var(--muted);font-size:var(--text-base);
  }
  .pages .nav-item {height:var(--layout-topbar-h);border-radius:0;}
  .pages :global(svg) {display:none;}
  .nav-item:hover:not(:disabled),.nav-item.active {background:transparent;color:var(--text);}
  .active {font-weight:var(--weight-semibold);}
  .pages .active::after {content:'';position:absolute;bottom:0;inset-inline:12px;height:2px;background:var(--accent);}
  .utilities .nav-item {padding:0 9px;font-size:var(--text-control);}
  @container mast (min-width:1081px) and (max-width:1330px) {
    .utilities .nav-item {padding-inline:8px;}
    .utilities .nav-item :global(svg){display:none;}
    .bar{gap:14px;}
    .nav-item {padding-inline:10px;}
  }
  .utilities .active,.utilities .nav-item:hover {background:var(--color-surface-active);}
  .foot:empty,.tools:empty {display:none;}
  .foot {gap:10px;font-size:var(--text-xs);color:var(--dim);}
  .foot-row {gap:6px;}
  .tools {gap:3px;position:relative;}
  .tools::before {content:'';width:1px;height:18px;background:var(--color-border-strong);margin-right:9px;}
  .tools :global(button.quiet:not(:hover):not([aria-expanded=true])) {border-color:transparent;}
  @container mast (max-width:1430px) {
    .foot-version,.running {position:absolute;clip-path:inset(50%);width:1px;height:1px;overflow:hidden;}
    .foot:not(:has(.foot-row)) {display:none;}
  }
  @container mast (max-width:1080px) {
    .utilities .nav-label {position:absolute;clip-path:inset(50%);width:1px;height:1px;overflow:hidden;}
    .utilities .nav-item {width:38px;min-height:38px;padding:0;}
    .utilities {gap:1px;}
    .nav-item {padding-inline:11px;}
  }
  @container mast (max-width:920px) {
    .bar {gap:10px;}
    .brand-type,.tools::before {display:none;}
    .nav-item {padding-inline:8px;}
    .tools {gap:0;}
    .tools :global(.top-action),.tools :global(.search-button){padding-inline:7px;}
    .tools :global(.search-button span){position:absolute;clip-path:inset(50%);width:1px;overflow:hidden;}
  }
  @container mast (max-width:760px) {
    .bar {flex-wrap:wrap;gap:0 10px;padding-top:6px;}
    .groups {order:2;flex-basis:100%;overflow-x:auto;}
    .pages .nav-item {height:44px;}
    .tools {margin-left:auto;}
  }
</style>
