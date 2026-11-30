<script lang="ts">
  import { onMount, onDestroy } from 'svelte'
  import { api, errText } from '../lib/api'
  import type { State } from '../lib/types'

  export let state: State
  export let onRefresh: () => Promise<void>

  let message = ''
  let busy = false
  let log = ''
  let timer: ReturnType<typeof setInterval> | null = null

  async function act(fn: () => Promise<string>) {
    if (busy) return
    busy = true
    message = '正在执行…'
    try {
      message = await fn()
    } catch (e) {
      message = errText(e)
    } finally {
      busy = false
      await onRefresh()
    }
  }

  async function loadLog() {
    try {
      log = await api.sessionLog(160)
    } catch {
      log = ''
    }
  }

  onMount(() => {
    loadLog()
    timer = setInterval(loadLog, 1500)
  })
  onDestroy(() => { if (timer) clearInterval(timer) })

  $: blockers = [
    state.ports.mismatch ? state.ports.mismatchMsg : '',
    !state.chain.ready ? state.chain.problem : '',
    !state.compatible ? `客户端与服务端版本不一致：${state.compatMsg}` : '',
  ].filter(Boolean)

  // 会话状态来自会话进程写的共享文件，不是进程名猜测。
  $: sessionActive = state.running.session
  $: canStart = blockers.length === 0 && !state.running.game && !sessionActive

  const phaseLabel: Record<string, string> = {
    starting: '正在启动',
    running: '运行中',
    cleaning: '正在收尾',
    failed: '启动失败',
    holding: '已占用',
  }
  $: phaseText = phaseLabel[state.running.sessionPhase] ?? state.running.sessionPhase
  $: modeText = state.running.sessionMode === 'official' ? '官方服' : '私服'
</script>

<header class="head">
  <div>
    <h1>总览</h1>
    <p class="muted sub">官方客户端与本地私服共用同一份安装。</p>
  </div>
  <div class="actions">
    <button class="quiet" on:click={() => act(() => api.stopServer())} disabled={busy || !state.running.server || state.running.game}>
      停止服务端
    </button>
    <button on:click={() => act(() => api.startOfficial())} disabled={busy || state.running.game || sessionActive}>
      官方服
    </button>
    <button class="primary" on:click={() => act(() => api.startPrivate())} disabled={busy || !canStart}>
      {state.running.game ? '游戏运行中' : sessionActive ? '会话进行中' : '启动私服'}
    </button>
  </div>
</header>

{#if sessionActive}
  <div class="session-bar">
    <span class="dot" data-tone={state.running.sessionPhase === 'failed' ? 'bad' : 'ok'} />
    <span class="session-mode">{modeText}</span>
    <span class="session-phase">{phaseText}</span>
    {#if state.running.sessionMsg}<span class="session-msg">{state.running.sessionMsg}</span>{/if}
    <span class="session-pid mono">PID {state.running.sessionPid}</span>
  </div>
{/if}

<p class="modes">
  <span class="mode"><b>官方服</b> 只打开 miHoYo Launcher，不注入、不改代理、不装证书。</span>
  <span class="mode"><b>私服</b> 起服务端 + 本地代理 + 注入，共用同一份客户端。两者互斥。</span>
</p>

{#if blockers.length}
  <div class="banner">
    <strong>启动前需要处理</strong>
    {#each blockers as b}<p>{b}</p>{/each}
  </div>
{/if}

{#if message}
  <div class="banner quiet-banner">{message}</div>
{/if}

<section class="grid">
  <div class="panel">
    <div class="panel-title">客户端</div>
    <div class="body">
      <div class="big mono">{state.client.version || '—'}</div>
      <div class="path mono" title={state.client.path}>{state.client.path || '未设置'}</div>
    </div>
  </div>

  <div class="panel">
    <div class="panel-title">
      服务端
      <span class="tag" data-tone={state.compatible ? 'ok' : 'bad'}>{state.compatible ? '版本一致' : '版本不一致'}</span>
    </div>
    <div class="body">
      <div class="big mono">{state.declared || '—'}</div>
      <div class="path mono" title={state.server.path}>{state.server.path || '未设置'}</div>
    </div>
  </div>

  <div class="panel">
    <div class="panel-title">运行状态</div>
    <div class="body rows">
      <div class="row"><span class="muted">游戏</span><span class="mono">{state.running.game ? `PID ${state.running.gamePid}` : '未运行'}</span></div>
      <div class="row"><span class="muted">服务端</span><span class="mono">{state.running.server ? `PID ${state.running.srvPid}` : '未运行'}</span></div>
      <div class="row"><span class="muted">端口</span><span class="mono">TCP {state.ports.httpPort} / UDP {state.ports.gamePort}</span></div>
    </div>
  </div>
</section>

<section class="panel log-panel">
  <div class="panel-title">
    会话日志
    <span class="dim mono">%AppData%\SilverWolfLauncher\logs</span>
  </div>
  <pre class="log">{log || '暂无会话日志。启动一次私服后这里会出现完整记录。'}</pre>
</section>

<style>
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 24px;
    margin-bottom: 26px;
  }
  h1 { font-size: 26px; font-weight: 600; letter-spacing: 0.01em; }
  .sub { margin-top: 5px; font-size: 13px; }
  .actions { display: flex; gap: 10px; flex: none; }

  .session-bar {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 18px;
    padding: 10px 14px;
    border: 1px solid var(--line);
    border-radius: var(--r-sm);
    background: var(--panel);
    font-size: 12.5px;
    color: var(--muted);
  }
  .session-mode { color: var(--text); font-weight: 500; }
  .session-phase { color: var(--accent); }
  .session-msg { color: var(--dim); }
  .session-pid { margin-left: auto; color: var(--dim); font-size: 11px; }

  .modes {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 28px;
    margin: -8px 0 22px;
    font-size: 12.5px;
    color: var(--dim);
  }
  .mode b { color: var(--muted); font-weight: 500; margin-right: 4px; }

  .banner {
    margin-bottom: 20px;
    padding: 13px 16px;
    border: 1px solid #3d3320;
    background: #17140e;
    border-radius: var(--r-sm);
    color: var(--warn);
    font-size: 13px;
  }
  .banner p { margin: 4px 0 0; color: #c9a86b; white-space: pre-wrap; }
  .quiet-banner { border-color: var(--line); background: var(--panel); color: var(--muted); }

  .grid {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 16px;
    margin-bottom: 20px;
  }

  .body { padding: 16px; }
  .big { font-size: 22px; letter-spacing: 0.01em; }
  .path {
    margin-top: 8px;
    font-size: 11px;
    color: var(--dim);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .rows { display: flex; flex-direction: column; gap: 9px; font-size: 13px; }
  .row { display: flex; justify-content: space-between; gap: 12px; }

  .log-panel { display: flex; flex-direction: column; min-height: 0; }
  pre.log { max-height: calc(100vh - 520px); min-height: 180px; }
</style>

