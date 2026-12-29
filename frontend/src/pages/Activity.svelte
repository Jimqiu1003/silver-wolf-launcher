<script lang="ts">
  import { onMount } from 'svelte'
  import { loadActivity } from '../lib/artwork'
  import type { ActivityView } from '../lib/view'
  import StateBlock from '../components/StateBlock.svelte'
  import NavIcon from '../shell/NavIcon.svelte'

  const games: Record<string,string> = {hsr:'崩坏：星穹铁道',genshin:'原神',zzz:'绝区零',wuwa:'鸣潮'}
  const label = (id:string) => games[id] || id || '启动器'
  let history: ActivityView | null = null
  let game = '', query = '', loading = false
  $: ids = [...new Set(history?.value.map(row=>row.gameId).filter(Boolean) ?? [])]
  $: needle = query.trim().toLowerCase()
  $: rows = (history?.value ?? []).filter(row => (!game || game===row.gameId) &&
    [row.kindLabel,row.detail,row.resultLabel,label(row.gameId)].join(' ').toLowerCase().includes(needle))
  async function load() {
    if (loading) return
    loading = true
    try { history = await loadActivity() } finally { loading = false }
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
  <div class="page-tools">
    <input class="filter" type="text" placeholder="搜索游戏、操作或结果" aria-label="搜索活动" bind:value={query}/>
    <select aria-label="按游戏筛选" bind:value={game}>
      <option value="">全部游戏</option>
      {#each ids as id}<option value={id}>{label(id)}</option>{/each}
    </select>
    <button class="quiet" disabled={loading} on:click={load}><NavIcon name="updates" size={16}/>刷新</button>
  </div>
  <section aria-label="操作记录">
    <h2>操作记录 <span class="dim">{rows.length}</span></h2>
    <ol>
      {#each rows as entry (entry.id)}
        <li>
          <time class="mono" datetime={entry.createdAt}>{entry.createdAt.replace('T', ' ').slice(0, 16)}</time>
          <div>
            <strong>{entry.kindLabel || entry.kind}</strong>
            <span class="game">{label(entry.gameId)}</span>
            {#if entry.detail}<p>{entry.detail}</p>{/if}
          </div>
          <span class:problem={entry.result === 'failed'}>{entry.resultLabel}</span>
        </li>
      {:else}
        <li>没有匹配的活动<button class="quiet" on:click={()=>{game='';query=''}}>清除筛选</button></li>
      {/each}
    </ol>
  </section>
{/if}

<style>
  .filter {flex:1;min-width:180px;height:var(--toolbar-height);}
  select {padding:8px 12px;border:1px solid var(--line);border-radius:var(--r-sm);background:var(--panel);}
  button {display:flex;align-items:center;gap:8px;}
  h2 {font-size:var(--text-md);padding-block:10px;}
  h2 span {font-weight:400;margin-left:8px;}
  ol {list-style:none;padding:0;margin:0;}
  li {display:grid;grid-template-columns:155px minmax(0,1fr) auto;align-items:baseline;gap:var(--space-4);
    padding:16px 0;border-top:1px solid var(--line);overflow-wrap:anywhere;}
  time,p,span {font-size:var(--text-control);color:var(--muted);}
  p {margin-top:4px;user-select:text;}
  .game {margin-left:12px;}
  .problem {color:var(--warn);}
  @container workspace (max-width:700px) {
    li {grid-template-columns:minmax(0,1fr) auto;row-gap:4px;}
    time {grid-column:1/-1;}
  }
</style>
