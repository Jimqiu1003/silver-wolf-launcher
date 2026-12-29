<script lang="ts">
  import { api, errText } from '../lib/api'
  import type { ModEdit, ModIndex, ModView } from '../lib/view'
  import { groupLabel, matchesMod, tagLabel } from '../lib/mod-library'
  import NavIcon from '../shell/NavIcon.svelte'
  import ModEntry from './ModEntry.svelte'

  export let id: string
  export let index: ModIndex
  export let items: ModView[]
  export let reload: () => Promise<void>

  let groupStrip: HTMLElement
  let allGroups = false
  function shiftGroups(by:number) {
    groupStrip?.scrollBy({left:by * groupStrip.clientWidth * .78,behavior:matchMedia('(prefers-reduced-motion: reduce)').matches?'instant':'smooth'})
  }
  let query = '', category = '*', status = '', tag = '', order = 'enabled'
  let selected: string[] = []
  let panel: 'presets'|'import'|'move'|'' = ''
  let preset = '', source = '', destination = ''
  let working = false, error = '', result = ''
  let pending: ModEdit | undefined
  let confirmText = ''
  const categoryOf = (m: ModView) => m.detail?.group ?? ''
  $: groups = new Map(index.groups.map(g => [g.path,g]))
  $: totals = counts(items)
  $: visibleGroups = [...totals.keys()].sort((a,b)=>groupLabel(groups.get(a)).localeCompare(groupLabel(groups.get(b)),'zh-CN'))
  $: tags = [...new Set(items.flatMap(m=>m.detail?.tags ?? []))].sort()
  $: if (category !== '*' && !totals.has(category)) category = '*'
  $: if (tag && !tags.includes(tag)) tag = ''
  $: filtered = items.filter(m => (category === '*' || category === categoryOf(m)) &&
    (!status || (status === 'on' && m.enabled) || (status === 'off' && !m.enabled) ||
    (status === 'favorite' && m.detail?.favorite) || (status === 'attention' && (!m.canToggle || groups.get(categoryOf(m))?.name === '_Conflicts'))) &&
    (!tag || m.detail?.tags?.includes(tag)) && matchesMod(m,groups.get(categoryOf(m)),query))
  $: listed = order === 'name' ? [...filtered].sort((a,b)=>a.name.localeCompare(b.name,'zh-CN'))
    : order === 'recent' ? [...filtered].sort((a,b)=>(b.detail?.modified ?? 0)-(a.detail?.modified ?? 0)) : filtered
  $: targets = listed.filter(m=>m.canToggle)
  $: chosen = targets.filter(m=>selected.includes(m.relPath))
  $: available = chosen.map(m=>m.relPath)
  $: all = chosen.length > 0 && chosen.length === targets.length
  $: busy = working || !!pending
  $: isLimited = query !== '' || category !== '*' || tag !== '' || status !== ''

  function counts(list: ModView[]) {
    const result = new Map<string, number>()
    for (const item of list) result.set(categoryOf(item), (result.get(categoryOf(item)) ?? 0) + 1)
    return result
  }
  function clearSelection() {
    selected = []
    if (panel === 'move') panel = ''
  }
  function clearFilters() {
    query = tag = status = ''
    category = '*'
    clearSelection()
  }
  function choose(path: string) {
    selected = selected.includes(path) ? selected.filter(p=>p!==path) : [...selected,path]
    if (!selected.length && panel === 'move') panel = ''
  }
  function show(which: typeof panel) {
    error = result = ''
    source = preset = ''
    panel = panel === which ? '' : which
    destination = category !== '*' && category ? category :
      index.groups.find(g=>g.name==='Unassigned')?.path ?? ''
  }

  async function refresh() {
    if (busy) return
    working = true
    error = result = ''
    panel = ''
    clearSelection()
    try { await reload() } finally { working = false }
  }
  async function browse(type:'folder'|'zip') {
    error = ''
    try {
      const value = await api.browse(type==='folder' ? '选择单个 MOD 文件夹' : '选择单个 MOD 的 ZIP 包',type)
      if (value) source = value
    } catch (e) { error = errText(e) }
  }
  async function openFolder() {
    try { await api.openModFolder(id) } catch (e) { error = errText(e) }
  }
  async function run(edit: ModEdit, confirmed=false) {
    if (working || (pending && !confirmed)) return false
    error = result = ''
    if (!confirmed) {
      const count = edit.paths?.length ?? 0
      const warning = edit.action === 'forget' ? '移除方案「'+edit.name+'」？本地 MOD 文件会保留。'
        : edit.action === 'restore' ? '应用「'+edit.name+'」并替换当前启停组合？'
        : edit.action === 'move' ? '移动 '+count+' 个 MOD 到「'+groupLabel(groups.get(edit.group ?? ''))+'」？'
        : edit.action === 'solo' ? '仅启用这一项，并停用同组其他 MOD？'
        : count > 1 && (edit.action === 'enable' || edit.action === 'disable') ?
          (edit.action === 'enable' ? '启用' : '停用')+'选中的 '+count+' 个 MOD？' : ''
      if (warning) { pending = edit; confirmText = warning; return false }
    }
    pending = undefined
    working = true
    try {
      result = await api.editMods(id,index.revision,edit)
      clearSelection()
      if (edit.action !== 'forget') panel = ''
      if (['move','import'].includes(edit.action)) {
        clearFilters()
        category = edit.group || '*'
      }
      await reload()
      return true
    } catch (e) {
      error = errText(e)
      return false
    } finally { working = false }
  }
</script>

<div class="workspace">
<div class="page-tools tools" aria-label="MOD 工具" role="group">
  <label class="search">
    <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 5 5"/></svg>
    <input type="search" aria-label="搜索 MOD" placeholder="搜索名称、角色、标签或作者" disabled={busy} bind:value={query} on:input={clearSelection}/>
  </label>
  <button class="quiet" disabled={busy} on:click={refresh}>刷新</button>
  <button class="quiet" disabled={busy} on:click={openFolder}>打开目录</button>
  <button aria-expanded={panel==='presets'} disabled={busy} on:click={() => show('presets')}>方案{index.presets.length ? ' · '+index.presets.length : ''}</button>
  <button class="primary" aria-expanded={panel==='import'} disabled={busy} on:click={() => show('import')}>导入 MOD</button>
</div>

{#if panel==='presets'}
  <section class="sheet" aria-label="启停方案">
    <div class="line">
      <strong>启停方案</strong>
      <button class="quiet" on:click={()=>show('')} disabled={busy}>收起</button>
    </div>
    <p class="muted">只保存当前目录的启停组合。增减 MOD 后，原方案会保留到列表重新匹配。</p>
    <div class="fields">
      <input type="text" aria-label="方案名称" placeholder="为当前搭配命名" maxlength="48" bind:value={preset} disabled={busy}/>
      <button disabled={busy || !items.length || !preset.trim()} on:click={()=>run({action:'save',name:preset})}>保存当前组合</button>
    </div>
    {#each index.presets as p (p.name)}
      <div class="fields plan">
        <span>{p.name} <small>{p.compatible ? p.enabled+' / '+p.total+' 启用' : '目录已变化'}</small></span>
        <button disabled={busy || !p.compatible} on:click={()=>run({action:'restore',name:p.name})}>应用</button>
        <button class="quiet" aria-label={'移除方案 '+p.name} disabled={busy} on:click={()=>run({action:'forget',name:p.name})}>移除</button>
      </div>
    {/each}
  </section>
{:else if panel==='import' || panel==='move'}
  <section class="sheet" aria-label={panel==='import' ? '导入本地 MOD' : '移动分组'}>
    <div class="line">
      <strong>{panel==='import' ? '导入本地 MOD' : '移动 '+available.length+' 个 MOD'}</strong>
      <button class="quiet" disabled={busy} on:click={()=>show('')}>取消</button>
    </div>
    {#if panel==='import'}
      <p class="muted">选择一个受信任的 MOD，复制后默认停用。保留原文件，不覆盖同名目录。</p>
      <div class="fields">
        <button disabled={busy} on:click={()=>browse('folder')}>选择文件夹</button>
        <button disabled={busy} on:click={()=>browse('zip')}>选择 ZIP</button>
        <span class="mono source">{source || '尚未选择文件'}</span>
      </div>
    {/if}
    <div class="fields">
      {#if index.groups.length}
        <select aria-label="目标分组" bind:value={destination} disabled={busy}>
          <option value="">选择角色或分组</option>
          {#each index.groups as g (g.path)}
            <option value={g.path}>{groupLabel(g)} · {g.path.split(/[\\/]/)[0]}</option>
          {/each}
        </select>
      {/if}
      {#if panel==='import'}
        <button class="primary" disabled={busy || !source || (!!index.groups.length && !destination)} on:click={()=>run({action:'import',source,group:destination})}>{working?'复制中…':'复制并导入'}</button>
      {:else}
        <button class="primary" disabled={busy || !available.length || !destination} on:click={()=>run({action:'move',paths:available,group:destination})}>移至此处</button>
      {/if}
    </div>
  </section>
{/if}

{#if index.skipped}<p class="note warn">跳过 {index.skipped} 个链接或无法识别的目录。可打开目录核对。</p>{/if}
<div class="feedback">
  {#if pending}
    <div role="alert" class="fields confirm">
      <span>{confirmText}</span>
      <button class="quiet" on:click={()=>pending=undefined}>取消</button>
      <button class="primary" on:click={()=>pending && run(pending,true)}>确认</button>
    </div>
  {:else if error}
    <div class="fields note warn" role="alert"><span>{error}</span><button on:click={refresh}>重新读取</button></div>
  {:else if result}
    <p class="note" role="status">{result}</p>
  {/if}
</div>

<div class="layout">
  {#if visibleGroups.length && index.groups.length}
    <div class="groups" class:expanded={allGroups || visibleGroups.length <= 4}>
      {#if visibleGroups.length>4 && !allGroups}
        <button class="slide" aria-label="上一组角色" on:click={()=>shiftGroups(-1)}><NavIcon name="prev" size={16}/></button>
      {/if}
    <nav class="categories" aria-label="角色与分组" id="mod-groups" bind:this={groupStrip}>
      <button class="all" aria-pressed={category==='*'} disabled={busy} on:click={()=>{category='*';clearSelection()}}>全部分组 <small>{items.length}</small></button>
      {#each visibleGroups as path (path)}
        {@const group = groups.get(path)}
        {@const name = groupLabel(group)}
        <button title={name} aria-pressed={category===path} disabled={busy} on:click={()=>{category=path;clearSelection()}}>
          {#if group?.icon && group.icon.startsWith('data:image/webp;base64,')}
            <img alt="" width="32" height="32" loading="lazy" src={group.icon}/>
          {:else}<span class="initial" aria-hidden="true">{name.slice(0,1)}</span>{/if}
          <span class="group-name">{name.split(' - ')[0]}{#if name.includes(' - ')}<small>{name.split(' - ').slice(1).join(' - ')}</small>{/if}</span>
          <small>{totals.get(path)}</small>
        </button>
      {/each}
    </nav>
      {#if visibleGroups.length>4}
        {#if !allGroups}
          <button class="slide" aria-label="下一组角色" on:click={()=>shiftGroups(1)}><NavIcon name="next" size={16}/></button>
        {/if}
        <button class="slide" aria-expanded={allGroups} aria-controls="mod-groups"
          aria-label={allGroups?'收起角色分组':'展开角色分组'} title={allGroups?'收起角色分组':'展开角色分组'}
          on:click={()=>allGroups=!allGroups}><NavIcon name={allGroups?'close':'library'} size={17}/></button>
      {/if}
    </div>
  {/if}
  <div class="results">
    <div class="filters">
      <select aria-label="启停状态" bind:value={status} disabled={busy} on:change={clearSelection}>
        <option value="">全部状态</option><option value="on">已启用</option><option value="off">已停用</option>
        <option value="favorite">已收藏</option><option value="attention">待排查</option>
      </select>
      {#if tags.length}
        <select aria-label="标签筛选" bind:value={tag} disabled={busy} on:change={clearSelection}>
          <option value="">全部标签</option>{#each tags as t}<option value={t}>{tagLabel(t)}</option>{/each}
        </select>
      {/if}
      <select aria-label="排序" bind:value={order} disabled={busy}>
        <option value="enabled">启用优先</option><option value="name">按名称</option><option value="recent">最近修改</option>
      </select>
      <div class="summary"><slot/></div>
      {#if isLimited}<button class="quiet" disabled={busy} on:click={clearFilters}>清除筛选</button>{/if}
    </div>
    <div class="bulk">
      <label><input type="checkbox" aria-label="全选当前结果" checked={all} indeterminate={!all && !!chosen.length} disabled={busy || !targets.length} on:change={()=>selected=all?[]:targets.map(m=>m.relPath)}/>
        {chosen.length ? '已选 '+chosen.length : listed.length+' 项'}</label>
      {#if chosen.length}
        <button disabled={busy || !chosen.some(m=>!m.enabled)} on:click={()=>run({action:'enable',paths:available})}>启用所选</button>
        <button disabled={busy || !chosen.some(m=>m.enabled)} on:click={()=>run({action:'disable',paths:available})}>停用所选</button>
        {#if index.groups.length}<button disabled={busy} on:click={()=>show('move')}>移动分组</button>{/if}
      {:else}
        <span class="muted tip">点击名称查看详情</span>
        {#if index.undo}<button class="quiet" disabled={busy} on:click={()=>run({action:'undo'})}>撤销上次切换</button>{/if}
      {/if}
    </div>
    {#if listed.length}
      <ul>
        {#each listed as item (item.relPath)}
          <ModEntry {id} revision={index.revision} {item} group={groups.get(categoryOf(item))} {busy}
            checked={selected.includes(item.relPath)} multiple={(totals.get(categoryOf(item)) ?? 0)>1} {choose} {run}/>
        {/each}
      </ul>
    {:else}
      <div class="empty">
        <strong>{items.length ? '没有匹配的 MOD' : '还没有 MOD'}</strong>
        {#if items.length}<button on:click={clearFilters}>清除筛选</button>{:else}<p>选择上方「导入 MOD」添加本地文件夹或 ZIP 包。</p>{/if}
      </div>
    {/if}
  </div>
</div>
</div>
<style>
  .workspace { min-width: 0; }
  .tools,.fields,.line,.filters,.bulk { display: flex; align-items: center; gap: var(--space-2); flex-wrap: wrap; }
  .tools { margin-bottom: var(--space-4); }
  .summary { margin-inline-start: auto; }
  button, select { min-height: var(--control-height); font-size: var(--text-control); }
  .tools button { min-height: var(--toolbar-height); }
  button { padding: 7px 12px; }
  .search { min-width: 190px; flex: 1; display: flex; align-items: center; border: 1px solid var(--color-border); border-radius: var(--radius-control); background: var(--color-base-bg); }
  .search:focus-within { outline: 2px solid var(--color-brand); }
  .search svg { width: 19px; height: 19px; stroke: var(--color-text-secondary); stroke-width: 1.7; fill: none; margin-left: 12px; }
  .search input { height: calc(var(--toolbar-height) - 2px); flex: 1; min-width: 0; background: transparent; border: 0; padding: 4px 10px; color: var(--color-text); font: inherit; outline: none; }
  .sheet { border: 1px solid var(--color-border-strong); border-radius: var(--radius-card); padding: var(--space-4); margin-bottom: var(--space-4); display: grid; gap: 12px; background: var(--color-base-bg); }
  .fields input, .fields select, .fields span { flex: 1; min-width: 100px; overflow-wrap: anywhere; }
  .fields .source, .sheet p, .tip { font-size: var(--text-sm); }
  .plan { padding-top: 10px; border-top: 1px solid var(--color-border); }
  .line { justify-content: space-between; }
  .layout {min-width:0;}
  .groups {display:flex; align-items:center; gap:4px; margin-bottom:var(--space-4); min-width:0;}
  .groups.expanded {align-items:start;}
  .slide {display:grid;place-items:center;flex:none;padding:0;width:34px;height:42px;background:transparent;border-color:transparent;color:var(--muted);}
  .slide:hover {color:var(--text);}
  .expanded .categories {flex-wrap:wrap;overflow:visible;}
  .tools button:not(.primary):not(:hover):not([aria-expanded=true]) { border-color:transparent; background:transparent; }
  .filters select:not(:hover) { background:var(--panel); border-color:var(--line); }
  .categories { display:flex;min-width:0;overflow-x:auto;scrollbar-width:none;gap:6px;flex:1;scroll-snap-type:x proximity; }
  .categories button {
    display:flex;flex:none;align-items:center;min-height:50px;padding:6px 11px;gap:9px;scroll-snap-align:start;
    max-width:190px;text-align:left;background:transparent;color:var(--muted);border-color:transparent;
  }
  .categories button:hover:not(:disabled) {background:var(--color-surface-hover); color:var(--text);}
  .categories button[aria-pressed=true] {background:var(--color-brand-soft); color:var(--text);border-color:var(--color-border-brand);}
  .categories button:focus-visible {outline-offset:-2px;}
  .categories .all {font-weight:600;}
  .categories img,.initial {width:32px;height:32px;flex:none;border-radius:50%;object-fit:cover;background:var(--color-surface);}
  .initial {display:grid;place-items:center;font-size:var(--text-control);color:var(--color-brand-hover);}
  .group-name, .group-name small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; display: block; }
  .group-name { flex: 1; min-width: 0; font-size: var(--text-sm); line-height: 1.5; }
  small { color: var(--color-text-muted); font-size: var(--text-xs); font-variant-numeric: tabular-nums; }
  .results { min-width: 0; }
  .filters { padding-block: 0 12px; }
  select { font-family: inherit; color: var(--color-text); background: var(--color-surface); border: 1px solid var(--color-border); padding: 6px 8px; border-radius: var(--radius-control); max-width: 100%; }
  select:focus-visible { outline: 2px solid var(--color-brand); }
  .bulk { min-height: 46px; background:var(--panel); border-radius:var(--radius-control) var(--radius-control) 0 0; border-top: 1px solid var(--color-border); color: var(--color-text-secondary); font-size: var(--text-sm); padding-right: 8px; }
  .bulk label { display: flex; align-items: center; height: 44px; gap: 12px; padding: 0 12px; cursor: pointer; font-variant-numeric: tabular-nums; }
  .bulk input { accent-color: var(--color-brand); width: 16px; height: 16px; margin: 0; }
  .tip { margin-right: auto; }
  .bulk button { min-height: 36px; padding: 5px 9px; }
  ul { padding: 0; margin: 0; list-style:none; }
  .empty { text-align:center; display: grid; justify-items:center; gap: 12px; padding: var(--space-10); color: var(--color-text-secondary); }
  .feedback { position: sticky; top: 0; z-index: 2; background: var(--color-app-bg); }
  .note,.confirm { margin: 0 0 12px; padding: 10px 14px; color: var(--color-success); background: var(--color-success-soft); border-radius: var(--radius-control); overflow-wrap: anywhere; font-size: var(--text-sm); }
  .warn,.confirm { color: var(--color-warning); background: var(--color-warning-soft); }
  @container workspace (max-width: 740px) {
    .categories { position: static; max-height: none; }
    .categories button { max-width: 200px; }
    .categories .all { gap: 8px; }
    .tools { gap: 6px; }
    .tools button { padding: 6px 9px; }
  }
  @container workspace (max-width: 600px) {
    .search { flex-basis: 100%; }
    .tip { display: none; }
    .summary { margin-left: 0; }
  }
</style>
