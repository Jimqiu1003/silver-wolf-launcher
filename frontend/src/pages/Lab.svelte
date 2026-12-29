<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { api, errText, type LabStatus, type LabPlayer } from '../lib/api'
  import GameHero from '../components/GameHero.svelte'
  import NavIcon from '../shell/NavIcon.svelte'
  import StateBlock from '../components/StateBlock.svelte'
  import ServerConsole from '../components/ServerConsole.svelte'
  import LabInventory from '../components/LabInventory.svelte'
  import { preferMods, gamePreference, clientStarted } from '../lib/preferences'

  export let gameId: string
  export let title: string
  export let server = false
  export let onStatus: (value: { game: boolean; server: boolean } | null) => void = () => {}
  export let onMods: () => void = () => {}

  let s: LabStatus | undefined
  let busy = '', notice = '', failure = ''
  let reading = false, mods = false, failed = false, disposed = false
  let players: LabPlayer[] | undefined
  let saves: HTMLDivElement | undefined
  let showLogs = server
  let queued = false
  let stopping = false
  let session = 0
  let modChoice = ''
  const pending: Record<string,string> = {
    start:'正在启动本机服务…', stop:'正在保存并关闭…', players:'正在读取本地存档…',
    import:'正在复制并核验存档…', check:'正在检查服务端版本…', update:'正在备份并更新服务端…',
    mods:'正在启动游戏和 MOD…', launch:'正在启动游戏…',
  }
  function perform(op: string, channel: string) {
    if (op === 'mods' || op === 'launch') {
      const { seconds } = gamePreference(gameId)
      if (seconds !== 60) return api.labLaunch(gameId,channel,op === 'mods',seconds)
    }
    return channel ? api.labAction(gameId, op, channel) : api.labAction(gameId, op)
  }
  const labels: Record<string,string> = {
    idle: '已停止', starting: '启动中', ready: '运行中', stopping: '关闭中',
    attention: '需要处理', failed: '已异常退出',
  }
  async function refresh() {
    if (disposed) return
    if (reading) { queued = true; return }
    reading = true
    try {
      const next = await api.labStatus(gameId)
      if (disposed) return
      if (s?.channel !== next.channel || s?.dir !== next.dir) {
        session++
        players = undefined
        if (!busy.startsWith('select-')) notice = ''
        if (modChoice !== next.channel) {
          mods = preferMods(gameId, !next.modIssue)
          modChoice = next.channel
        }
      }
      if (gameId === 'genshin' && (next.phase !== 'ready' || next.serverIssue)) players = undefined
      s = next
      onStatus({ game: !!s.gamePID, server: s.phase === 'ready' && !s.serverIssue })
      failure = ''
    } catch (e) {
      failure = errText(e)
      session++
      players = undefined
      s = undefined
      if (!disposed) onStatus(null)
    } finally {
      reading = false
      if (queued) { queued = false; await refresh() }
    }
  }

  async function act(op: string) {
    if (busy || !s) return
    const channel = s.channel, current = session
    busy = op
    failed = false
    notice = ''
    try {
      if (op === 'players') {
        const result = await api.labPlayers(gameId, channel)
        if (current === session && !disposed) {
          players = result
          await tick()
          if (!disposed && !document.hidden) saves?.scrollIntoView?.({block:'nearest'})
        }
      } else {
        const result = await perform(op, channel)
        if ((op === 'launch' || op === 'mods') && current === session && !disposed) {
          try { await clientStarted() } catch (e) {
            failed = true
            notice = '已检测到游戏，窗口操作失败，' + errText(e)
            return
          }
        }
        if (current === session || op.startsWith('select-')) notice = result
        if (op === 'update' || op.startsWith('select-') || op === 'import') players = undefined
      }
    } catch (e) { if (current === session) { failed = true; notice = errText(e) } }
    finally { await refresh(); busy = '' }
  }

  async function cancelStart() {
    if (stopping || s?.phase !== 'starting') return
    stopping = true
    try { notice = await perform('stop',s.channel); failed = false }
    catch(e) { failed = true; notice = errText(e) }
    finally { stopping = false; await refresh() }
  }

  onMount(() => {
    refresh()
    const timer = setInterval(() => { if (!document.hidden && !reading) refresh() }, 3000)
    return () => { disposed = true; clearInterval(timer); onStatus(null) }
  })
  $: stopped = s?.phase === 'idle' || s?.phase === 'failed'
  $: ready = s?.phase === 'ready' && !s.serverIssue
  $: blocked = !!s?.clientIssue || !!s?.serverIssue || !!(mods ? s?.modIssue : s?.launchIssue) || (!stopped && !ready)
  $: currentEdition = s?.editions?.find(e => e.id === s?.channel)
  $: locked = !!busy || stopping || !stopped || !!s?.gamePID
</script>

{#if failure}
  <StateBlock state="error" title="无法读取本机环境" message={failure} actionLabel="重新读取" onAction={refresh}/>
{:else if !s}
  <StateBlock state="loading" title="正在检查本机环境"/>
{:else}
  {#if !server}
    <GameHero {gameId} gameName={title} versionLabel={s.version ? '版本 ' + s.version : currentEdition?.installing ? '未完整安装' : '版本未知'}
      detail={s.server + ' · 本机私服'} hint={s.client}>
      <div class="hero-actions">
        {#if s.gamePID}
          <button disabled={!!busy} on:click={() => act('close')}>退出游戏</button>
        {:else}
          <button class="primary" disabled={!!busy || blocked} on:click={() => act(mods ? 'mods' : 'launch')}>
            {busy === 'launch' || busy === 'mods' ? '正在启动…' : '启动游戏'}
          </button>
          {#if gameId === 'genshin'}
            <span class="mod-mode" title={s.launchIssue}>通过 {s.importer} 启动</span>
          {:else}
            <label><input type="checkbox" bind:checked={mods} disabled={!!busy}/> 使用 {s.importer} MOD</label>
          {/if}
        {/if}
      </div>
      <p class="reason">{s.localConnection ? '已检测到本机 TCP 连接' : s.gamePID ? '游戏运行中 · PID ' + s.gamePID :
        s.phase === 'starting' ? s.message : s.clientIssue ? '当前客户端不可用，可单独运行服务端' : s.serverIssue ? '服务端需要处理，详情见下方' : blocked ? '请检查下方的启动条件' : ready ? '本机服务已就绪' : '启动游戏时会自动启动本机服务'}</p>
    </GameHero>

  {/if}
  {#if s.editions?.length > 1}
    <div class="edition-bar page-tools">
      <div class="segments choices" role="group" aria-label="游戏版本">
        {#each s.editions as ed}
          <button aria-pressed={ed.id === s.channel} disabled={locked} title={ed.client}
            on:click={() => ed.id !== s?.channel && act('select-' + ed.id)}>
            {ed.label}
            {#if ed.installing}<span>未完整安装</span>{:else if !ed.version}<span>未识别</span>{/if}
          </button>
        {/each}
      </div>
      <span class="muted">{!stopped || s.gamePID ? '退出游戏并停服后可切换' : gameId==='wuwa' ? '两个客户端共用本地服务端和存档' : '每个版本独立保存存档和日志'}</span>
    </div>
  {/if}
  {#if !server}
    <section class="panel conditions" aria-label="启动条件">
      <div class="row">
        <b>客户端</b>
        <div>
          {#if s.clientIssue}<p class="warn">{s.clientIssue}</p>{/if}
          {#if !s.clientIssue && !mods && s.launchIssue}<p class="warn">{s.launchIssue}</p>{/if}
          {#if s.referenceVersion}<p class="reference">另检测到共享客户端 {s.referenceVersion}，仅核对版本，不切换或改写。</p>{/if}
          <p class="path mono" title={s.client}>{s.client}</p>
        </div>
        <button class="quiet" disabled={!!busy} on:click={() => act('client-folder')}>打开游戏目录</button>
      </div>
      <div class="row">
        <b>{s.importer}</b>
        <p class:warn={mods && !!s.modIssue} class:muted={!mods}>{s.modIssue || '启动配置已就绪'}</p>
        <button class="quiet" on:click={onMods}>管理 MOD</button>
      </div>
    </section>
  {/if}

  <section class="panel service" aria-label="本机服务端">
    <header class="panel-title">
      <div class="actions">
        <h2>{s.server}</h2>
        {#if s.serverVersion}<span class="version mono">{s.serverVersion}</span>{/if}
        <span class="mono">127.0.0.1</span>
        <span class="tag" data-tone={s.serverIssue || s.phase === 'failed' || s.phase === 'attention' ? 'warn' : ready ? 'ok' : undefined}>
          {s.canImport ? '待导入' : s.serverIssue ? '检查异常' : labels[s.phase] || '未知'}
        </span>
      </div>
      <div class="actions">
        <button class="quiet" disabled={reading} on:click={refresh}><NavIcon name="updates" size={15}/>刷新环境</button>
        {#if s.canImport && stopped}
          <button class="primary" disabled={locked} on:click={() => act('import')}>导入存档副本</button>
        {:else if s.phase === 'starting'}
          <button disabled={stopping || !!s.gamePID} on:click={cancelStart}>取消启动</button>
        {:else}
          <button class:primary={stopped && (server || blocked)} disabled={!!busy || stopping || s.phase === 'stopping' || (stopped ? !!s.serverIssue : !!s.gamePID)}
            on:click={() => act(stopped ? 'start' : 'stop')}>
            {s.phase === 'stopping' ? '关闭中' : stopped ? '启动服务端' : '停止服务端'}
          </button>
        {/if}
      </div>
    </header>
    {#if s.serverIssue || (s.message && !ready && s.phase !== 'idle')}
      <p class="feedback" class:warn={!!s.serverIssue || failed || s.phase === 'failed' || s.phase === 'attention'}>{s.serverIssue || s.message}</p>
    {/if}
    {#if s.ports?.length}
      <div class="ports">
        {#each s.ports as port}
          <article>
            <div class="actions"><span class="dot" data-tone={port.conflict ? 'warn' : port.verified ? 'ok' : undefined}></span>{port.role}</div>
            <div class="endpoint mono"><span>{port.protocol} {port.port}</span>
              <span class:warn={port.conflict}>{port.conflict ? '端口冲突' : port.verified ? 'PID '+port.pid : '未监听'}</span></div>
          </article>
        {/each}
      </div>
    {/if}
    <div class="tools actions">
      <button class="quiet" aria-expanded={showLogs} on:click={() => { showLogs = !showLogs }}>
        <NavIcon name="logs" size={15}/>{showLogs ? '收起日志' : '服务器日志'}
      </button>
      {#if players}
        <button class="quiet" on:click={() => players = undefined}>{gameId === 'zzz' ? '隐藏角色' : '隐藏账号'}</button>
      {:else}
        <button class="quiet" disabled={!!busy || (gameId === 'genshin' && !ready)}
          title={gameId === 'genshin' && !ready ? '启动原神服务端后可读取本地账号和背包' : '仅从本地读取'}
          on:click={() => act('players')}>{gameId === 'zzz' ? '读取角色与装备' : '读取账号与背包'}</button>
      {/if}
      <button class="quiet" disabled={!!busy} title={s.dir} on:click={() => act('folder')}>打开服务端目录</button>
      {#if s.canUpdate}
        <button class="quiet check" disabled={!!busy} on:click={() => act('check')}>检查更新</button>
        <button disabled={locked} title={stopped ? '仅更新当前服务端，保留存档备份' : '停服后可更新'} on:click={() => act('update')}>备份并更新</button>
      {:else if s.channel === 'local'}
        <span class="check muted">保留本地版本</span>
      {/if}
    </div>
    {#if busy || notice || stopping}<p class="feedback" class:warn={failed} role="status">{stopping ? '正在取消启动…' : busy ? pending[busy] || '正在处理…' : notice}</p>{/if}
    {#if players}
      <div class="saves" bind:this={saves}>
        {#each players as player}
          <LabInventory {player}/>
        {:else}<p>{gameId === 'zzz' ? '此版本暂无本地角色存档' : '此服务端暂无本地账号'}</p>{/each}
      </div>
    {/if}
    {#if showLogs}
      {@const channel=s.channel}
      {#key channel}<ServerConsole read={()=>perform('logs', channel)}/>{/key}
    {/if}
  </section>
{/if}

<style>
  .conditions {background:transparent;border-inline:none;border-radius:0;}
  .conditions .row {margin-inline:0;}
  .conditions .row b {font-weight:600; font-size:var(--text-control);}
  .conditions .row .path {font-size:var(--text-sm);}
  .service .ports .endpoint {font-size:var(--text-control);}
  .edition-bar .choices {background:transparent; border:none;padding:0;gap:6px;}
  .edition-bar .choices button {min-height:36px;}
  .edition-bar .choices button[aria-pressed=true] {background:var(--color-surface);border-color:var(--color-border-strong);}
  .edition-bar .choices button[aria-pressed=false]:hover:not(:disabled) {background:var(--color-surface-hover);}
  .hero-actions label,.hero-actions .mod-mode {display:inline-flex;align-items:center;gap:9px;
    background:var(--hero-controls);border:1px solid var(--hero-rule);color:var(--hero-text);font-size:var(--text-control);
    padding:9px 14px;min-height:42px;border-radius:var(--radius-control);}
  .hero-actions label {cursor:pointer;}

  .actions, button, label { display:flex; align-items:center; gap:8px; }
  .actions { flex-wrap:wrap; }
  .edition-bar { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:8px; }
  .edition-bar, .check, .version, .mod-mode { font-size:12px; font-variant-numeric:tabular-nums; }
  .choices button span { color:var(--muted); font-size:11px; }
  button { font-size:var(--text-control); padding:6px 11px; white-space:nowrap; gap:6px; }
  label { cursor:pointer; font-size:13px; }
  input { accent-color:var(--accent); margin:0; width:16px; height:16px; }
  .path, .endpoint { font-size:12px; color:var(--muted); }
  .conditions, .feedback, .saves { font-size:13px; overflow-wrap:anywhere; }
  .row { display:grid; align-items:center; grid-template-columns:72px minmax(0,1fr) auto; gap:12px; margin:0 var(--layout-panel-pad); padding:12px 0; }
  .row + .row, .tools, .saves { border-top:1px solid var(--line); }
  .reference {color:var(--muted); line-height:1.8;}
  .path { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; user-select:text; }
  .warn { color:var(--warn); }
  .panel-title { row-gap: var(--space-2); }
  h2 { font-size:15px; color:var(--text); }
  .ports { display:grid; grid-template-columns:repeat(auto-fit,minmax(206px,1fr)); padding:16px 0; }
  article { padding:0 var(--layout-panel-pad); }
  article + article { border-left:1px solid var(--line); }
  .endpoint { display:flex; justify-content:space-between; margin-top:6px; font-variant-numeric:tabular-nums; }
  .tools { padding:10px var(--layout-panel-pad); }
  .check { margin-left:auto; }
  .feedback { padding:10px var(--layout-panel-pad); }
  .saves { padding:14px var(--layout-panel-pad); }
  .row > div { min-width: 0; }
  .edition-bar .muted { font-size: var(--text-sm); }
  @media (max-height:800px) {
    .row { padding:8px 0; }
    .ports { padding:12px 0; }
  }
  @container workspace (max-width:710px) {
    .ports { grid-template-columns:1fr; gap:10px; }
    article { display:flex; justify-content:space-between; }
    article + article { border-left: 0; }
    .endpoint { gap:20px; margin-top:0; }
    .check { margin-left:0; }
    .row { grid-template-columns: 56px minmax(0,1fr) auto; gap: 8px; }
  }
</style>
