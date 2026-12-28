<script lang="ts">
  import NavIcon from './NavIcon.svelte'
  export let activeRoute = ''
  export let title = ''
  export let subtitle = ''
</script>

<header class="topbar">
  <div class="bar-content">
    <div class="titles">
      {#if activeRoute}<NavIcon name={activeRoute === 'tasks' ? 'downloads' : activeRoute} size={21}/>{/if}
      {#if activeRoute === 'dashboard' || !activeRoute}
        <p class="title">{title}</p>
      {:else}
        <h1 class="title" id={activeRoute === 'tasks' ? 'task-center-heading' : 'page-heading'} tabindex="-1">{title}</h1>
      {/if}
      {#if subtitle}<span class="subtitle">{subtitle}</span>{/if}
    </div>
    <div class="right"><slot name="right" /></div>
  </div>
</header>

<style>
  .topbar {
    flex: none;
    height: var(--layout-topbar-h);
    padding-inline: var(--layout-pad-x);
    padding-top: var(--space-3);
    background: var(--color-app-bg);
  }
  .bar-content, .titles, .right { display: flex; align-items: center; }
  .bar-content {
    height: 100%;
    margin-inline: auto;
    max-width: var(--layout-content-max);
    justify-content: space-between;
    gap: var(--space-4);
  }
  .titles { min-width: 0; gap: 10px; }
  .titles :global(svg) { color: var(--color-brand-hover); flex: none; }
  .title, .subtitle { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .title { font-size: 22px; font-weight: var(--weight-semibold); line-height: var(--leading-tight); flex: none; }
  .title:focus { outline: none; }
  .subtitle {
    border-left: 1px solid var(--color-border-strong);
    padding-left: var(--space-3);
    margin-left: var(--space-1);
    font-size: var(--text-control);
    line-height: 1.35;
    color: var(--color-text-secondary);
  }
  .right :global(button.quiet:not(:hover)) { border-color: transparent; }
  .right { gap: var(--space-2); flex: none; }
  @media (max-width: 950px) {
    .titles { gap: var(--space-2); }
    .subtitle { padding-left: var(--space-2); margin-left: 0; font-size: var(--text-sm); }
  }
</style>
