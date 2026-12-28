<script lang="ts">
  import { api, errText } from '../lib/api'
  import type { Settings, State } from '../lib/types'

  export let capabilities: readonly string[]
  export let state: State
  export let onRefresh: () => Promise<void>

  export let stale = false
  export let dirty = false
  export let suggestedSRMI = ''
  let baseline = { ...state.config }
  let draft: Settings = { ...baseline }
  let message = ''
  let busy = false

  function same(a: Settings, b: Settings) {
    return (Object.keys(a) as (keyof Settings)[]).every(k => a[k] === b[k])
  }

  function reset(config: Settings) {
    baseline = { ...config }
    draft = { ...config }
    dirty = false
    message = ''
  }

  $: if (!dirty && !busy && !same(baseline, state.config)) reset(state.config)
  $: conflict = dirty && !same(baseline, state.config)
  $: invalidPorts = [draft.httpPort, draft.gamePort, draft.proxyPort]
    .some(port => !Number.isInteger(port) || port < 0 || port > 65535)
  $: warning = stale ? '状态已过期，刷新后再保存。'
    : conflict ? '其他操作已更改配置。请先复制需要保留的修改，再点“重新载入”。'
    : state.running.session || state.running.sessionPhase === 'unknown' ? '会话结束且状态可确认后才可保存。'
    : invalidPorts ? '端口须为 0 到 65535 之间的整数。' : ''

  function edit<K extends keyof Settings>(key: K, value: Settings[K]) {
    draft = { ...draft, [key]: value }
    dirty = !same(draft, baseline)
    message = ''
  }

  const paths = [
    { key: 'gamePath', label: '客户端目录', folder: 'game', cap: '' },
    { key: 'serverPath', label: '服务端目录', folder: 'server', cap: 'external-server' },
    { key: 'caPath', label: '根证书目录', folder: 'ca', cap: 'network-hook' },
    { key: 'hookDLL', label: '注入 DLL', folder: '', cap: 'network-hook' },
    { key: 'srmiDir', label: 'SRMI 目录', folder: 'srmi', cap: 'mod-injection' },
  ] as const

  async function browse(field: typeof paths[number]) {
    busy = true
    try {
      const path = await api.browse('选择' + field.label, field.folder ? 'folder' : 'dll')
      if (path) edit(field.key, path)
    } catch (e) {
      message = errText(e)
    } finally {
      busy = false
    }
  }

  $: needed = paths.filter(f => f.key !== 'srmiDir' && (!f.cap || capabilities.includes(f.cap)))
  $: missing = needed.filter(f => !draft[f.key].trim())
  async function discover() {
    busy = true
    try {
      const initialServer = state.firstRun && draft.serverPath === baseline.serverPath && !state.compatible
      const found = await api.discoverSettings(draft.gamePath, initialServer ? '' : draft.serverPath)
      if (initialServer && found.serverPath && capabilities.includes('external-server')) edit('serverPath', found.serverPath)
      let count = 0
      for (const f of paths) {
        if (f.cap && !capabilities.includes(f.cap)) continue
        if (!draft[f.key] && found[f.key]) { edit(f.key, found[f.key]); count++ }
      }
      if (found.serverPath && found.serverPath === draft.serverPath && found.httpPort && found.gamePort
        && capabilities.includes('external-server') && draft.httpPort === baseline.httpPort && draft.gamePort === baseline.gamePort
        && (!baseline.serverPath || state.firstRun || state.ports.mismatch)) {
        edit('httpPort', found.httpPort)
        edit('gamePort', found.gamePort)
      }
      message = '已补全 ' + count + ' 个空路径，请核对路径和端口后保存。'
    } catch (e) { message = errText(e) } finally { busy = false }
  }

  async function save() {
    if (busy || warning || (!dirty && !state.firstRun)) return
    busy = true
    try {
      message = await api.saveSettings(draft)
      baseline = { ...draft }
      dirty = false
      await onRefresh()
    } catch (e) {
      message = errText(e)
    } finally {
      busy = false
    }
  }

  async function open(which: string) {
    try {
      message = await api.openFolder(which)
    } catch (e) {
      message = errText(e)
    }
  }
</script>

<div class="save-bar">
  <header class="head">
    <div>
      <h2>当前游戏设置</h2>
      <p class="muted sub" role="status">{warning || message || (dirty ? '有未保存的更改，切换页面会保留草稿。' : '保存前会检查所选路径。')}</p>
    </div>
    <div class="actions">
      {#if dirty}
        <button disabled={busy} on:click={() => reset(state.config)}>{conflict ? '重新载入' : '撤销更改'}</button>
      {/if}
      <button class="primary" on:click={save} disabled={busy || (!dirty && !state.firstRun) || !!warning}>保存</button>
    </div>
  </header>
  {#if warning && message}<p role="alert">{message}</p>{/if}
</div>

<fieldset disabled={busy}>
<section class="panel" id="paths" tabindex="-1">
  <div class="guide">
    <div>
      <strong>{state.firstRun ? '首次配置' : '本地资源'} · 已填写 {needed.length - missing.length} / {needed.length}</strong>
      <p class="muted">{missing.length ? '待选择：' + missing.map(f => f.label).join('、') : '核对路径与服务端端口，保存后回到总览检查兼容性。'}</p>
      {#if state.firstRun || missing.length}
        <progress aria-label="路径填写进度" max={needed.length} value={needed.length - missing.length}></progress>
      {/if}
    </div>
    <button on:click={discover} disabled={busy || stale || conflict}>查找本地资源</button>
  </div>
  <div class="panel-title">路径</div>
  <div class="body">
    {#each paths as field}
      {#if !field.cap || capabilities.includes(field.cap)}
        <div class="inline">
          <label for={field.key}>{field.label}</label>
          <input id={field.key} class="mono" type="text" value={draft[field.key]}
            on:input={(e) => edit(field.key, e.currentTarget.value)} />
          <button class="quiet" aria-label={'浏览' + field.label} on:click={() => browse(field)}>浏览</button>
          {#if field.key==='srmiDir' && !draft.srmiDir && suggestedSRMI && draft.gamePath===state.config.gamePath}
            <button title={suggestedSRMI} on:click={()=>edit('srmiDir',suggestedSRMI)}>采用 XXMI</button>
          {/if}
          {#if field.folder}
            <button class="quiet" aria-label={'打开' + field.label} disabled={!draft[field.key] || draft[field.key] !== state.config[field.key]}
              on:click={() => open(field.folder)}>打开</button>
          {/if}
        </div>
      {/if}
    {/each}
  </div>
</section>

{#if capabilities.includes('external-server') || capabilities.includes('network-hook')}
<section class="panel">
  <div class="panel-title">端口</div>
  <div class="body">
    {#if state.ports.mismatch && draft.serverPath === state.config.serverPath}
      <div class="inline">
        <span>当前服务端使用 HTTP {state.ports.httpPort} 和 UDP {state.ports.gamePort}</span>
        <button class="quiet" on:click={() => {
          edit('httpPort', state.ports.httpPort)
          edit('gamePort', state.ports.gamePort)
        }}>填入这两个端口</button>
      </div>
    {/if}
    <div class="triple">
      {#if capabilities.includes('external-server')}
      <label class="field">
        <span>dispatch / gateway</span>
        <input class="mono" type="number" min="0" max="65535" id="httpPort" value={draft.httpPort} on:input={(e) => edit('httpPort', e.currentTarget.valueAsNumber)} />
      </label>
      <label class="field">
        <span>游戏 UDP</span>
        <input class="mono" type="number" min="0" max="65535" value={draft.gamePort} on:input={(e) => edit('gamePort', e.currentTarget.valueAsNumber)} />
      </label>
      {/if}
      {#if capabilities.includes('network-hook')}
      <label class="field">
        <span>本地代理（0 = 随机）</span>
        <input class="mono" type="number" min="0" max="65535" value={draft.proxyPort} on:input={(e) => edit('proxyPort', e.currentTarget.valueAsNumber)} />
      </label>
      {/if}
    </div>
    <p class="hint">HTTP 和 UDP 端口应与服务端 Config.json 一致。填 0 使用默认值 21000 和 23301。</p>
  </div>
</section>

{/if}
{#if capabilities.includes('mod-injection')}
<section class="panel">
  <div class="panel-title">模型注入</div>
  <div class="body">
    <label class="switch">
      <input type="checkbox" checked={draft.enableMods} on:change={(e) => edit('enableMods', e.currentTarget.checked)} />
      <span>启动时一并注入 SRMI 的 d3d11.dll</span>
    </label>
    <p class="hint">
      默认关闭：模型注入会拖慢启动，3DMigoto 出问题时的日志噪声也更大。
      开启前需确认 SRMI 目录可用。{#if Number.isInteger(state.chain.modCount)}当前目录有 {state.chain.modCount} 个 MOD。{/if}
    </p>
  </div>
</section>

{/if}

</fieldset>
<style>
  .guide { padding: 16px var(--layout-panel-pad); display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:12px; border-bottom:1px solid var(--line); }
  .guide p { margin:5px 0; font-size:13px; }
  progress { width:min(260px,100%); height:6px; accent-color:var(--color-brand); }
  fieldset { display: grid; gap: var(--layout-card-gap); border: 0; margin: 0; padding: 0; min-width: 0; }
  .save-bar { position: sticky; top: 0; z-index: 2; background: var(--color-base-bg); padding: var(--space-3) 0; }
  .save-bar p { overflow-wrap: anywhere; }
  .head > div:first-child { min-width: 0; }
  .inline label { width: 90px; flex: none; font-size: 13px; color: var(--muted); }
  .inline, .field { scroll-margin-top: 100px; }
  #paths:focus { outline: 1px solid var(--accent); }

  .head {
    display: flex;
    justify-content: space-between;
    gap: var(--space-3);
    align-items: center;
    flex-wrap: wrap;
  }
  h2 { font-size: var(--text-md); font-weight: var(--weight-semibold); }
  .sub { margin-top: 4px; font-size: var(--text-sm); }
  .actions { display: flex; gap: var(--space-2); flex: none; }
  .actions button, .guide button { min-height: var(--control-height); font-size: var(--text-control); }
  .inline input.mono, .field input.mono { font-family: var(--font-mono); font-size: var(--text-sm); }
  .field { min-width: 0; }
  @container workspace (max-width: 570px) {
    .inline { flex-wrap: wrap; }
    .inline label { width: 100%; }
    .inline input { flex: 1 1 145px; }
  }

  .body { padding: var(--layout-panel-pad); display: flex; flex-direction: column; gap: 16px; }

  .field { display: flex; flex-direction: column; gap: 7px; font-size: var(--text-control); color: var(--muted); }
  .inline { display: flex; align-items: center; gap: 8px; }
  .inline input { flex: 1; min-width: 0; }
  .inline button { flex: none; padding: 6px 12px; min-height: var(--control-height); font-size: var(--text-control); }

  .triple { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-3); }

  .hint { color: var(--dim); font-size: 12px; line-height: 1.7; }

  .switch { display: flex; align-items: center; gap: 10px; font-size: 13px; color: var(--text); }
  .switch input { width: 16px; height: 16px; accent-color: var(--accent); }
</style>
