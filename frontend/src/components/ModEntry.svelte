<script lang="ts">
  import { api, errText } from '../lib/api'
  import { formatSize, groupLabel, modTitle, tagLabel } from '../lib/mod-library'
  import type { ModView, ModGroup, ModEdit, ModInspection } from '../lib/view'

  export let id: string
  export let revision: string
  export let item: ModView
  export let group: ModGroup | undefined
  export let busy: boolean
  export let checked: boolean
  export let multiple: boolean
  export let choose: (path: string) => void
  export let run: (edit: ModEdit) => Promise<boolean>
  let open = false
  let detail: ModInspection | undefined
  let problem = ''
  let tags = '', notes = ''
  let request = 0
  $: title = modTitle(item)
  $: path = item.relPath

  async function inspect() {
    open = !open
    const seq = ++request
    if (!open) return
    tags = item.detail?.tags?.join('，') ?? ''
    notes = item.detail?.notes ?? ''
    problem = ''
    detail = undefined
    try {
      const result = await api.inspectMod(id, revision, path)
      if (seq === request) detail = result
    } catch (e) {
      if (seq === request) problem = errText(e)
    }
  }
  async function save() {
    if (await run({action:'edit', paths:[path], tags:tags.split(/[,，]/).filter(Boolean), notes})) open = false
  }
</script>

<li class:checked class:open>
  <div class="entry">
    <label class="check">
      <input type="checkbox" aria-label={'选择 '+title} disabled={busy || !item.canToggle} {checked} on:change={() => choose(path)}/>
    </label>
    <button class="identity" aria-expanded={open} title={path} on:click={inspect}>
      {#if group?.icon?.startsWith('data:image/webp;base64,')}
        <img class="avatar" src={group.icon} alt="" loading="lazy"/>
      {/if}
      <span class="caption">
        <strong>{title}</strong>
        <span class="line">
          {#if group}<span>{groupLabel(group)}</span>{/if}
          {#each (item.detail?.tags ?? []).slice(0, 3) as tag}
            <span class="kind">{tagLabel(tag)}</span>
          {/each}
          {#if item.detail?.preview}<span>有预览</span>{/if}
          {#if !group && !item.detail?.tags?.length}<span>{item.dirName !== title ? item.dirName : '查看详情与快捷键'}</span>{/if}
        </span>
      </span>
    </button>
    <button class="star" disabled={busy || !item.canToggle} aria-pressed={!!item.detail?.favorite} aria-label={'收藏 '+title}
      title={item.detail?.favorite ? '取消收藏' : '收藏'} on:click={() => run({action:'favorite',paths:[path]})}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m12 3 2.8 5.7 6.2.9-4.5 4.4 1.1 6.2-5.6-2.9-5.6 2.9L7.5 14 3 9.6l6.2-.9z"/></svg>
    </button>
    <button role="switch" aria-label={'切换 '+title} aria-checked={item.enabled} disabled={busy || !item.canToggle}
      on:click={() => run({action:item.enabled ? 'disable' : 'enable', paths:[path]})}>
      <span>{!item.canToggle ? '不可切换' : item.enabled ? '已启用' : '已停用'}</span><i></i>
    </button>
  </div>
  {#if !item.canToggle}<p class="warn">{item.reason || '无法安全切换，请检查目录名'}</p>{/if}
  {#if open}
    <section aria-label={title+' 详情'}>
      <div class="filename mono">{path}</div>
      {#if problem}<p role="alert">{problem}</p>
      {:else if !detail}<p class="muted">正在读取文件信息…</p>
      {:else}
        {#if detail.preview}<img src={detail.preview} alt={title+' 的本地预览'} />{/if}
        <div class="meta">
          <span>{detail.files} 个文件</span><span>{formatSize(detail.bytes)}</span>
          <span>{detail.ini} 份 INI</span>
          {#if item.detail?.author}<span>作者 {item.detail.author}</span>{/if}
          {#if detail.partial}<span class="warn">仅统计部分文件</span>{/if}
        </div>
        {#if detail.bindings?.length}
          <div class="keys">快捷键 {#each detail.bindings as key}<kbd>{key}</kbd>{/each}</div>
        {:else if !detail.ini}<p class="warn">未发现可加载的 INI，请核对文件结构。</p>{/if}
      {/if}
      <label>标签<input type="text" bind:value={tags} placeholder="用逗号分隔" disabled={busy || !item.canToggle} /></label>
      <label>备注<textarea bind:value={notes} rows="2" maxlength="1000" disabled={busy || !item.canToggle}></textarea></label>
      <div class="buttons">
        <button class="primary" disabled={busy || !item.canToggle} on:click={save}>保存到银狼</button>
        {#if multiple && group && !['_Conflicts','Unassigned'].includes(group.name)}
          <button disabled={busy || !item.canToggle} title="同时停用本组其他 MOD"
            on:click={() => run({action:'solo',paths:[path]})}>本组仅启用此项</button>
        {/if}
        <button class="quiet" on:click={inspect}>收起</button>
      </div>
    </section>
  {/if}
</li>
<style>
  li { border-top: 1px solid var(--color-border); }
  li:hover { background: var(--color-surface-hover); }
  li.checked, li.open { background: var(--color-brand-softer); }
  .entry { display: grid; grid-template-columns: 40px minmax(0,1fr) 40px auto; align-items: center; padding: 6px 12px 6px 0; }
  .check, button.star { display: grid; place-items: center; width: 40px; height: 40px; cursor: pointer; }
  input[type=checkbox] { accent-color: var(--color-brand); width: 16px; height: 16px; cursor: pointer; }
  .entry button:hover:not(:disabled), .entry button { border: 0; background: transparent; padding: 0; }
  .entry button:hover:not(:disabled) { color: var(--color-brand-hover); }
  .avatar {width:38px;height:38px;border-radius:var(--radius-control);object-fit:cover;flex:none;}
  .identity { display:flex; align-items:center; gap:12px;min-height: 52px; text-align: left; min-width: 0; }
  .caption {display:grid;grid-template-columns:minmax(0,1.5fr) minmax(0,1fr);width:100%;min-width:0;align-items:center;gap:22px;}
  @container workspace (max-width:780px) {.identity .caption {grid-template-columns:minmax(0,1fr); gap:2px;}}
  strong {font-weight:var(--weight-medium);font-size:var(--text-base);}
  .line, .filename, .meta { font-size: var(--text-sm); color: var(--color-text-secondary); }
  .line { display: flex; align-items: center; gap: 8px; min-height: 20px; }
  .line span, strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .line .kind { flex: 0 1 auto; max-width: 88px; color: var(--color-text-muted); }
  svg { width: 18px; height: 18px; stroke: currentColor; fill: none; stroke-width: 1.6; stroke-linejoin: round; }
  .star { color: var(--color-text-muted); }
  .star[aria-pressed=true] { color: var(--color-warning); }
  .star[aria-pressed=true] svg { fill: currentColor; }
  button[role=switch] { min-height: 40px; display: flex; align-items: center; justify-content: end; gap: 9px; font-size: var(--text-sm); color: var(--color-text-secondary); width: 98px; }
  [role=switch] i { display: block; width: 34px; height: 20px; border-radius: 12px; background: var(--color-elevated); border: 1px solid var(--color-border-strong); padding: 3px; }
  i::after { content: ''; display: block; width: 12px; height: 12px; background: var(--color-text-secondary); border-radius: 50%; transition: transform var(--duration-fast) var(--ease); }
  [role=switch][aria-checked=true] i { background: var(--color-brand); }
  [aria-checked=true] i::after { transform: translateX(14px); background: var(--hero-ink); }
  [aria-checked=true] span { color: var(--color-text-secondary); }
  section { display: grid; gap: 12px; padding: 4px 16px 18px 40px; overflow-wrap: anywhere; }
  section label { display: grid; grid-template-columns: 40px minmax(0,1fr); align-items: center; gap: 8px; font-size: var(--text-sm); }
  section img { max-width: 100%; max-height: 270px; border-radius: var(--radius-control); object-fit: contain; }
  .keys,.meta,.buttons { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .meta { gap: 16px; }
  .keys { font-size: var(--text-sm); }
  kbd { padding: 2px 7px; border-radius: 5px; border: 1px solid var(--color-border-strong); background: var(--color-input-bg); font-family: var(--font-mono); }
  textarea { background: var(--color-input-bg); color: var(--color-text); border: 1px solid var(--color-border-strong); border-radius: var(--radius-control); padding: 8px; font: inherit; resize: vertical; }
  .warn { color: var(--color-warning); font-size: var(--text-sm); }
  li > .warn { padding: 0 16px 12px 40px; }
  [role=alert] { color: var(--color-danger); }
  @media (max-width: 780px) { .line .kind:nth-child(n+3) { display: none; } section { padding-left: 16px; } }
  @media (prefers-reduced-motion: reduce) { i::after { transition: none; } }
</style>
