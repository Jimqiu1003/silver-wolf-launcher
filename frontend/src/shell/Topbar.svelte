<script lang="ts">
  export let activeRoute = ''
  export let title = ''
  export let subtitle = ''
</script>

<header class="topbar" class:visually-hidden={activeRoute === 'dashboard'}>
  <div class="bar-content">
    <div class="titles">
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
  .topbar:not(.visually-hidden) {
    width:calc(100% - 2 * var(--layout-pad-x)); margin-inline:auto;max-width:var(--layout-content-max);
    padding-block:clamp(18px,3.4vh,42px) var(--layout-pad-y);
  }
  .bar-content,.titles,.right {display:flex;align-items:center;min-width:0;gap:var(--space-4);}
  .bar-content {justify-content:space-between;}
  .title,.subtitle {white-space:nowrap;overflow:hidden;text-overflow:ellipsis;}
  .title {font-size:clamp(23px,2.2vw,34px);font-weight:600;line-height:1.3;flex:none;}
  .title:focus {outline:none;}
  .subtitle {font-size:var(--text-control);color:var(--muted);line-height:1.5;}
</style>
