<script lang="ts">
  import { onMount } from 'svelte'
  import { loadActivity } from '../lib/artwork'
  import type { ActivityView } from '../lib/view'
  import StateBlock from '../components/StateBlock.svelte'

  let history: ActivityView | null = null
  async function load() {
    history = await loadActivity()
  }
  onMount(load)
</script>

{#if !history}
  <StateBlock state="loading" title="正在读取活动记录" />
{:else if history.state === 'error' || history.state === 'unknown'}
  <StateBlock state="error" title="读取活动记录失败" message={history.message} actionLabel="重试" onAction={load} />
{:else if !history.value.length}
  <StateBlock state="empty" title="暂无活动记录" message={history.message} actionLabel="刷新" onAction={load} />
{:else}
  <section class="panel" aria-label="操作记录">
    <div class="panel-title"><h2>操作记录</h2><button class="quiet" on:click={load}>刷新</button></div>
    <ol>
      {#each history.value as entry (entry.id)}
        <li>
          <span>{entry.detail || entry.kindLabel || entry.kind}</span>
          <span class="muted">{entry.resultLabel}</span>
          <time class="mono dim" datetime={entry.createdAt}>{entry.createdAt.replace('T', ' ').slice(0, 16)}</time>
        </li>
      {/each}
    </ol>
  </section>
{/if}

<style>
  ol { list-style: none; padding: 0; margin: 0; }
  li { display: grid; grid-template-columns: minmax(0,1fr) auto auto; align-items: center;
    gap: var(--space-4); padding: 14px var(--layout-panel-pad); overflow-wrap: anywhere; }
  li + li { border-top: 1px solid var(--color-border); }
  time, .muted { font-size: var(--text-control); }
  @container workspace (max-width: 600px) {
    li { grid-template-columns: minmax(0,1fr) auto; row-gap: 4px; }
    time { grid-column: 1 / -1; }
  }
</style>
