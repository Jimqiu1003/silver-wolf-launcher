<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText, type LabStatus, type LabPlayer } from '../lib/api'
  export let gameId: string
  export let title: string
  export let server = false
  let s: LabStatus | undefined
  let busy = '', notice = '', failure = '', logs = '', logError = ''
  let reading = false, mods = false
  let players: LabPlayer[] | undefined
  let showLogs = server
  const labels: Record<string,string> = { idle:'已停止', starting:'启动中', ready:'运行中', stopping:'关闭中', attention:'需要处理', failed:'启动异常' }
  async function refresh() {
    if (reading) return
    reading = true
    try {
      s = await api.labStatus(gameId)
      failure = ''
      if (showLogs) {
        try { logs = await api.labAction(gameId, 'logs'); logError = '' }
        catch (e) { logError = errText(e) }
      }
    } catch (e) { failure = errText(e); s = undefined }
    finally { reading = false }
  }
  async function act(op: string) {
    if (busy) return
    busy = op
    notice = '正在处理…'
    try {
      if (op === 'players') {
        players = undefined
        players = await api.labPlayers(gameId)
        notice = ''
      } else {
        notice = await api.labAction(gameId, op)
        if (op === 'update') players = undefined
      }
    } catch (e) { notice = errText(e) }
    finally { await refresh(); busy = '' }
  }
  onMount(() => {
    refresh()
    const timer = setInterval(() => { if (!document.hidden) refresh() }, 3000)
    return () => clearInterval(timer)
  })
  $: stopped = s?.phase === 'idle' || s?.phase === 'failed'
</script>

<section aria-label={title}>
  <header>
    <div><small>GAME LAB　/　{server ? '本机服务' : '独立客户端'}</small>
      <h1>{title} <span>{s?.version || '版本待确认'}</span></h1></div>
    <button disabled={reading} on:click={refresh}>刷新</button>
  </header>
  {#if failure}<p class="warn" role="alert">{failure}</p>
  {:else if !s}<p>正在检查本机环境…</p>
  {:else}
    {#if !server}
      <div class="hero">
        <strong>{s.localConnection ? '已检测到本机 TCP 连接' : s.gamePID ? '游戏运行中' : '启动私服'}</strong>
        <p>{s.client}</p>
        <div class="actions">
          {#if s.gamePID}
            <button disabled={!!busy} on:click={() => act('close')}>退出游戏</button>
          {:else}
            <button class="main" disabled={!!busy || !!s.clientIssue || !!s.serverIssue || (mods && !!s.modIssue) || (!stopped && s.phase !== 'ready')} on:click={() => act(mods ? 'mods' : 'launch')}>启动游戏</button>
            <label><input type="checkbox" bind:checked={mods} disabled={!!busy}/> 使用 {s.importer} MOD</label>
          {/if}
        </div>
        {#if s.clientIssue}<p class="warn">{s.clientIssue}</p>{/if}
        {#if s.modIssue}<p>{s.modIssue}</p>{/if}
      </div>
    {/if}
    <header><h2>{s.server} <span>127.0.0.1</span></h2>
      <strong class:ok={s.phase === 'ready' && !s.serverIssue}>{s.serverIssue ? '检查异常' : labels[s.phase] || '未知'}</strong>
    </header>
    <p class:warn={!!s.serverIssue}>{s.serverIssue || s.message || s.dir}</p>
    {#each s.ports || [] as port}
      <div class="port"><b>{port.role}</b><code>{port.protocol}　{port.port}</code>
        <span class:ok={port.verified} class:warn={port.conflict}>{port.conflict ? '端口冲突' : port.verified ? '已核验 · PID '+port.pid : '未监听'}</span></div>
    {/each}
    <div class="actions">
      <button class="main" disabled={!!busy || (stopped ? !!s.serverIssue : !!s.gamePID || s.phase === 'stopping')} on:click={() => act(stopped ? 'start' : 'stop')}>{stopped ? '启动服务端' : '停止服务端'}</button>
      <button disabled={!!busy} on:click={() => act('check')}>检查更新</button>
      <button disabled={!!busy || !stopped} on:click={() => act('update')}>备份并更新</button>
      <button disabled={!!busy} on:click={() => act('folder')}>打开目录</button>
    </div>
    <p role="status">{notice}</p>
    <div class="actions">
      <button aria-expanded={showLogs} on:click={() => { showLogs = !showLogs; if (showLogs) refresh() }}>{showLogs ? '收起日志' : '服务器日志'}</button>
      <button disabled={!!busy} on:click={() => act('players')}>读取账号与背包</button>
      {#if players}<button on:click={() => players = undefined}>隐藏账号</button>{/if}
    </div>
    {#if players}
      <p>当前存档 · 不提供明文密码或实时在线状态</p>
      {#each players as player}
        <details><summary>{player.name}　UID {player.uid}　等级 {player.level || '未知'}</summary>
          {#each player.items || [] as item}<div class="port">物品 {item.id} × {item.count}</div>
          {:else}<p>暂无可读取的普通物品</p>{/each}
        </details>
      {:else}<p>此服务端暂无本地账号</p>{/each}
    {/if}
    {#if showLogs}<pre>{logError || logs || '暂无日志'}</pre>{/if}
  {/if}
</section>

<style>
  section{max-width:920px;margin:auto;color:#f3f4fa;padding:8px 4px 40px}
  header,.actions,.port{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
  .actions{justify-content:flex-start;margin:18px 0 8px}
  small{color:#baafff;letter-spacing:.14em}
  h1,h2{margin:6px 0;font-weight:600}
  h1{font-size:30px}h2{font-size:20px}
  p,span,label{font-size:13px;color:#b8bdcd;line-height:1.6;overflow-wrap:anywhere}
  p{margin:8px 0}span{font-weight:400}
  .hero{background:linear-gradient(112deg,#28253e,#191c27);padding:22px;border-radius:14px;margin:16px 0 26px}
  .hero strong{font-size:18px}
  button{background:#262b3b;color:inherit;border:1px solid #41475d;padding:9px 15px;border-radius:8px;cursor:pointer}
  button.main{background:#6754c9;border-color:#8977ed}
  button:hover:enabled{filter:brightness(1.2)}button:disabled{opacity:.52;cursor:default}
  .port,details{border-bottom:1px solid #323646;padding:11px 0;font-size:14px}
  .port span{min-width:140px;text-align:right}
  .ok{color:#81ddbe}.warn{color:#ffca89}
  summary{cursor:pointer}
  pre{background:#101219;color:#cdd1df;max-height:340px;overflow:auto;padding:16px;white-space:pre-wrap;overflow-wrap:anywhere;border-radius:8px}
</style>
