<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText, type LabStatus, type LabPlayer } from '../lib/api'
  import GameHero from '../components/GameHero.svelte'
  import NavIcon from '../shell/NavIcon.svelte'
  import StateBlock from '../components/StateBlock.svelte'

  export let gameId: string
  export let title: string
  export let server = false
  export let onStatus: (value: { game: boolean; server: boolean } | null) => void = () => {}
  export let onMods: () => void = () => {}

  let s: LabStatus | undefined
  let busy = '', notice = '', failure = '', logs = '', logError = ''
  let reading = false, mods = false, failed = false, disposed = false
  let players: LabPlayer[] | undefined
  let showLogs = server
  let queued = false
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
      s = next
      onStatus({ game: !!s.gamePID, server: s.phase === 'ready' && !s.serverIssue })
      failure = ''
      if (showLogs) {
        try { logs = await api.labAction(gameId, 'logs'); logError = '' }
        catch (e) { logError = errText(e) }
      }
    } catch (e) {
      failure = errText(e)
      s = undefined
      if (!disposed) onStatus(null)
    } finally {
      reading = false
      if (queued) { queued = false; await refresh() }
    }
  }

  async function act(op: string) {
    if (busy) return
    busy = op
    failed = false
    notice = ''
    try {
      if (op === 'players') {
        players = await api.labPlayers(gameId)
      } else {
        notice = await api.labAction(gameId, op)
        if (op === 'update') players = undefined
      }
    } catch (e) { failed = true; notice = errText(e) }
    finally { await refresh(); busy = '' }
  }

  onMount(() => {
    refresh()
    const timer = setInterval(() => { if (!document.hidden && !reading) refresh() }, 3000)
    return () => { disposed = true; clearInterval(timer); onStatus(null) }
  })
  $: stopped = s?.phase === 'idle' || s?.phase === 'failed'
  $: ready = s?.phase === 'ready' && !s.serverIssue
  $: blocked = !!s?.clientIssue || !!s?.serverIssue || (mods && !!s?.modIssue) || (!stopped && !ready)
  $: transitioning = s?.phase === 'starting' || s?.phase === 'stopping'
</script>

{#if failure}
  <StateBlock state="error" title="无法读取本机环境" message={failure} actionLabel="重新读取" onAction={refresh}/>
{:else if !s}
  <StateBlock state="loading" title="正在检查本机环境"/>
{:else}
  {#if !server}
    <GameHero {gameId} gameName={title} versionLabel={s.version ? '版本 ' + s.version : '版本未知'}
      detail="独立客户端" hint={s.client}>
      <div class="launch actions">
        {#if s.gamePID}
          <button disabled={!!busy} on:click={() => act('close')}>退出游戏</button>
        {:else}
          <button class="primary" disabled={!!busy || blocked} on:click={() => act(mods ? 'mods' : 'launch')}>
            {busy === 'launch' || busy === 'mods' ? '正在启动…' : '启动游戏'}
          </button>
          <label><input type="checkbox" bind:checked={mods} disabled={!!busy}/> 使用 {s.importer} MOD</label>
        {/if}
      </div>
      <p class="reason">{s.localConnection ? '已检测到本机 TCP 连接' : s.gamePID ? '游戏运行中 · PID ' + s.gamePID :
        blocked ? '请检查下方的启动条件' : ready ? '本机服务已就绪' : '启动游戏时会自动启动本机服务'}</p>
    </GameHero>

    <section class="panel conditions" aria-label="启动条件">
      <div class="row">
        <b>客户端</b>
        <div>
          {#if s.clientIssue}<p class="warn">{s.clientIssue}</p>{/if}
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
        <span class="mono">127.0.0.1</span>
        <span class="tag" data-tone={s.serverIssue || s.phase === 'failed' || s.phase === 'attention' ? 'warn' : ready ? 'ok' : undefined}>
          {s.serverIssue ? '检查异常' : labels[s.phase] || '未知'}
        </span>
      </div>
      <div class="actions">
        <button class="quiet" disabled={reading} on:click={refresh}><NavIcon name="updates" size={15}/>刷新环境</button>
        <button class:primary={stopped} disabled={!!busy || transitioning || (stopped ? !!s.serverIssue : !!s.gamePID)}
          on:click={() => act(stopped ? 'start' : 'stop')}>
          {transitioning ? labels[s.phase] : stopped ? '启动服务端' : '停止服务端'}
        </button>
      </div>
    </header>
    {#if s.serverIssue || (s.message && !ready && s.phase !== 'idle')}
      <p class="feedback warn">{s.serverIssue || s.message}</p>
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
      <button class="quiet" aria-expanded={showLogs} on:click={() => { showLogs = !showLogs; if (showLogs) refresh() }}>
        <NavIcon name="logs" size={15}/>{showLogs ? '收起日志' : '服务器日志'}
      </button>
      {#if players}
        <button class="quiet" on:click={() => players = undefined}>隐藏账号</button>
      {:else}
        <button class="quiet" disabled={!!busy} on:click={() => act('players')}>读取账号与背包</button>
      {/if}
      <button class="quiet" disabled={!!busy} title={s.dir} on:click={() => act('folder')}>打开服务端目录</button>
      <button class="quiet check" disabled={!!busy} on:click={() => act('check')}>检查更新</button>
      <button disabled={!!busy || !stopped} title={stopped ? '备份存档并编译上游源码' : '停服后可更新'} on:click={() => act('update')}>备份并更新</button>
    </div>
    {#if busy || notice}<p class="feedback" class:warn={failed} role="status">{busy ? '正在处理…' : notice}</p>{/if}
    {#if players}
      <div class="saves">
        {#each players as player}
          <details><summary>{player.name}　UID {player.uid}　等级 {player.level || '未知'}</summary>
            {#each player.items || [] as item}<p>物品 {item.id} × {item.count}</p>
            {:else}<p>暂无可读取的普通物品</p>{/each}
          </details>
        {:else}<p>此服务端暂无本地账号</p>{/each}
      </div>
    {/if}
    {#if showLogs}<pre class="log">{logError || logs || '暂无日志'}</pre>{/if}
  </section>
{/if}

<style>
  .actions, button, label { display:flex; align-items:center; gap:8px; }
  .actions { flex-wrap:wrap; }
  button { font-size:12px; padding:6px 11px; white-space:nowrap; gap:6px; }
  .launch { margin:24px 0 10px; gap:20px; }
  .launch button { padding:11px 26px; font-size:15px; }
  label { cursor:pointer; font-size:13px; }
  input { accent-color:var(--accent); margin:0; width:16px; height:16px; }
  .reason, .path, .endpoint { font-size:12px; color:var(--muted); }
  .conditions, .feedback, .saves { font-size:13px; overflow-wrap:anywhere; }
  .row { display:grid; align-items:center; grid-template-columns:72px minmax(0,1fr) auto; gap:12px; margin:0 18px; padding:12px 0; }
  .row + .row, .tools, .saves, .log { border-top:1px solid var(--line); }
  .path { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; user-select:text; }
  .warn { color:var(--warn); }
  .panel-title { padding:10px 18px; flex-wrap:wrap; text-transform:none; letter-spacing:normal; }
  h2 { font-size:15px; color:var(--text); }
  .ports { display:grid; grid-template-columns:repeat(auto-fit,minmax(206px,1fr)); padding:16px 0; }
  article { padding:0 18px; }
  article + article { border-left:1px solid var(--line); }
  .endpoint { display:flex; justify-content:space-between; margin-top:6px; }
  .tools { padding:10px 18px; }
  .check { margin-left:auto; }
  .feedback { padding:10px 18px; }
  .saves { padding:14px 18px; }
  summary { cursor:pointer; }
  .log { max-height:340px; user-select:text; }
  @media (max-width:900px) {
    .ports { grid-template-columns:1fr; gap:10px; }
    article { display:flex; justify-content:space-between; }
    .endpoint { gap:20px; margin-top:0; }
    .check { margin-left:0; }
  }
</style>
