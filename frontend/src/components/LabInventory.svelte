<script lang="ts">
  import { tick } from 'svelte'
  import type { LabPlayer } from '../lib/api'
  export let player: LabPlayer
  let open = false
  let search = ''
  let page = 0
  let list: HTMLUListElement | undefined
  async function changePage(next: number) {
    page = next
    await tick()
    if (list) list.scrollTop = 0
  }
  const size = 40
  $: query = search.trim().toLowerCase()
  $: items = player.items ?? []
  $: matches = !open ? [] : !query ? items : items.filter(item =>
    [item.id, item.name, item.kind].some(part => part?.toLowerCase().includes(query)))
  $: pages = Math.ceil(matches.length / size)
  $: start = page * size
</script>

<details bind:open on:toggle={() => { if (!open) page = 0 }}>
  <summary>
    {player.name || '本地角色'}
    <span class="mono">{player.uid ? 'UID ' + player.uid : '暂无角色'}</span>
    {#if player.level}<span>等级 {player.level}</span>{/if}
    <span class="muted">{items.length.toLocaleString()} 项</span>
  </summary>
  {#if open}
    {#if items.length}
      <div class="filter">
        <input type="search" aria-label="搜索背包" placeholder="名称、分类或物品 ID"
          bind:value={search} on:input={() => changePage(0)}/>
        <span class="muted" role="status">{matches.length ? (start+1)+'–'+Math.min(start+size,matches.length)+' / '+matches.length : '没有匹配项'}</span>
        {#if pages > 1}
          <button class="quiet" disabled={!page} on:click={() => changePage(page-1)}>上一页</button>
          <button class="quiet" disabled={page+1 >= pages} on:click={() => changePage(page+1)}>下一页</button>
        {/if}
      </div>
      <ul bind:this={list}>
        {#each matches.slice(start,start+size) as item}
          <li>
            <span class="muted">{item.kind || item.id}</span>
            <span>{item.name || '物品 ' + item.id}</span>
            <span class="mono">× {item.count}</span>
          </li>
        {/each}
      </ul>
    {:else}<p class="muted">此存档暂无可读取的物品</p>{/if}
  {/if}
</details>

<style>
  details { font-variant-numeric:tabular-nums; }
  details:not(:first-child) { border-top:1px solid var(--line); }
  summary { cursor:pointer; padding:10px 0; overflow-wrap:anywhere; }
  summary span { margin-left:12px; font-size:12px; }
  .filter { display:flex; flex-wrap:wrap; gap:8px; align-items:center; padding:4px 0 10px; font-size:12px; }
  input { flex:1; min-width:150px; }
  button { font-size:12px; padding:6px 10px; }
  ul { list-style:none; padding:0; margin:0; max-height:320px; overflow:auto; user-select:text; }
  li { border-top:1px solid var(--line); display:grid; grid-template-columns:80px minmax(0,1fr) max-content; gap:10px; padding:8px 4px; }
  li span { overflow-wrap:anywhere; }
</style>
