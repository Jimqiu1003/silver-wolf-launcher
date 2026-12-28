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
</div></div>


<style>
  .mast { padding-inline: var(--layout-pad-x); border-bottom: 1px solid var(--color-border); container: mast / inline-size; }
  .bar,.brand,.groups,.group,.foot,.foot-row,.nav-item { display:flex; align-items:center; }
  .bar { max-width:var(--layout-content-max); margin:auto; gap:clamp(12px,2vw,32px); min-height:62px; }
  .brand { gap:9px; }
  .brand-mark { width:34px; height:34px; border-radius:9px; }
  .brand-type { display:grid; line-height:1.2; }
  .brand-a { font-size:10px; letter-spacing:.19em; color:var(--color-text-secondary); }
  .brand-b { font-size:13px; letter-spacing:.14em; font-weight:700; }
  .switcher { width:clamp(112px,13vw,164px); }
  .groups { flex:1; min-width:0; justify-content:space-between; gap:12px; }
  .group { gap:4px; }
  .utilities .nav-item { font-size:var(--text-control); }
  .nav-item {
    position:relative; gap:7px; justify-content:center; white-space:nowrap;
    padding:0 11px; min-height:44px; background:transparent; border:0;
    color:var(--color-text-secondary); font-size:var(--text-base);
  }
  .nav-item:hover:not(:disabled),.nav-item.active { background:transparent; color:var(--color-text); }
  .active { font-weight:var(--weight-semibold); }
  .active::after {
    content:''; position:absolute; bottom:0; inset-inline:10px; height:2px;
    background:var(--color-brand); border-radius:2px;
  }
  .pages :global(svg) { display:none; }
  .foot:empty { display:none; }
  .foot { gap:10px; font-size:var(--text-xs); color:var(--color-text-muted); }
  .foot-row { gap:6px; padding:8px 0; }
  @container mast (max-width: 1240px) {
    .running { position:absolute; clip-path:inset(50%); width:1px; height:1px; overflow:hidden; }
  }
  @container mast (max-width: 1040px) {
    .utilities .nav-label { position:absolute; clip-path:inset(50%); width:1px; height:1px; overflow:hidden; }
    .utilities .nav-item { width:40px; padding:0; }
  }
  @container mast (max-width: 870px) {
    .brand-type,.foot-version { display:none; }
    .nav-item { padding-inline:8px; }
    .bar { gap:10px; }
  }
  @container mast (max-width: 720px) {
    .bar { flex-wrap:wrap; gap:0 10px; padding-top:6px; }
    .groups { order:2; flex-basis:100%; overflow-x:auto; }
    .foot { margin-left:auto; }
    .running { position:static; clip-path:none; width:auto; height:auto; }
  }
</style>
