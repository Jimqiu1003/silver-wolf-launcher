<script lang="ts">
  import { onMount, onDestroy } from 'svelte'
  import { api } from '../lib/api'
  import type { ProxyRow, State } from '../lib/types'

  export let state: State

  $: result = state.running.connection
  $: summary = result?.sampled ? [
    result.checkedAt || '进行中', result.reused ? '复用服务端' : '新启动服务端',
    result.proxyOn ? '系统代理开' : '系统代理关',
    result.proxyObserved ? '观察到代理连接' : result.proxyOn ? '未观察到代理连接' : '未采样代理连接',
    result.stage, result.confirmed ? '握手已确认' : '握手未确认',
  ].join(' · ') : ''

  let reviews: {time: string; stage: string}[] = []
  let historyError = ''
  const guide: Record<string, [string,string]> = {
    boot: ['初始化未完成','核对服务端资源加载日志与可用磁盘空间。'],
    ports: ['端口检查失败','对比下方的端口、进程和服务端配置。'],
    service: ['接口未就绪','核对服务端 HTTP 端口与服务端日志。'],
    failed: ['启动中断','在会话日志中查看启动失败前的最后一条消息。'],
    waiting: ['等待分发','启动后稍候，过早退出也会停在此阶段。'],
    delayed: ['未确认分发','核对客户端版本和本地组件。若显示官方登录页，请先退出。'],
    dispatch: ['收到分发响应','尚未确认本地登录，请核对登录界面。'],
    login: ['登录已验证','检查网关地址和服务端运行状态。'],
    gateway: ['网关已收到请求','若已经点了进入游戏，请核对 UDP 端口归属。'],
    handshake: ['握手未完成','检查服务端同一时间的连接错误和版本兼容性。'],
    confirmed: ['握手已确认','已完成本地密钥交换，实际进场以画面为准。'],
    offline: ['服务端退出','查看服务端退出前的错误，确认保存完成后再重启。'],
    unknown: ['证据不足','请检查服务端日志是否可读，或是否由其他程序启动。'],
  }
  async function loadHistory() {
    try { reviews = (await api.sessionReviews()) ?? []; historyError = '' }
    catch { historyError = '暂时无法读取启动历史' }
  }
  let rows: ProxyRow[] = []
  let timer: ReturnType<typeof setInterval> | null = null

  async function load() {
    try {
      rows = (await api.proxyLog(120)) ?? []
    } catch {
      rows = []
    }
  }

  onMount(() => {
    load()
    void loadHistory()
    let previous = state.running.connection
    timer = setInterval(() => {
      void load()
      if (previous?.stage !== state.running.connection?.stage || previous?.checkedAt !== state.running.connection?.checkedAt || previous?.message !== state.running.connection?.message) {
        previous = state.running.connection
        void loadHistory()
      }
    }, 4000)
  })
  onDestroy(() => { if (timer) clearInterval(timer) })

  $: stats = rows.reduce(
    (acc, r) => {
      if (r.route === 'redirect') acc.redirect++
      else if (r.route === 'tunnel') acc.tunnel++
      else acc.passthrough++
      return acc
    },
    { redirect: 0, tunnel: 0, passthrough: 0 },
  )

  function tone(r: ProxyRow): string {
    if (r.tls?.startsWith('fail')) return 'bad'
    if (r.route === 'tunnel') return 'warn'
    return 'ok'
  }
</script>

<header class="head">
  <div>
    <h3>网络诊断</h3>
    <p class="muted sub">本地探测直连回环地址。代理或虚拟网卡的存在不能单独说明故障原因。</p>
  </div>
</header>

{#if state.running.connection}
  <section class="panel">
    <div class="panel-title">{state.running.session ? '本次私服' : '上次私服'} · {state.running.connection.confirmed ? '已确认本地握手' : '未确认连接'}</div>
    <div class="body">
      <p>{state.running.connection.message}</p>
      {#if summary}
        <label>对照摘要（点击全选，Ctrl+C 复制）
          <input readonly value={summary} on:focus={(e) => e.currentTarget.select()} />
        </label>
        {#if result?.proxyOn}
          <p class="muted">只采样启动后前 90 秒内游戏到本机系统代理端口的连接。采样可能漏掉短连接，命中也无法判定哪条请求走了代理。</p>
        {/if}
      {/if}
      <p class="muted">服务端探测、端口监听和普通网络请求都不能证明玩家已连接。手动启动的服务端若没有输出到启动器日志，连接可能无法确认。</p>
    </div>
  </section>
{/if}

{#if reviews.length || historyError}
  <section class="panel review">
    <div class="panel-title">近期启动 · 最后观察到的阶段</div>
    <div class="body">
      {#if historyError}<p>{historyError}</p>{/if}
      {#each reviews as review}
        <div class="record">
          <time class="mono muted">{review.time}</time>
          <strong data-tone={review.stage === 'confirmed' ? 'ok' : 'warn'}>{guide[review.stage]?.[0] ?? '未知阶段'}</strong>
          <span class="muted">{guide[review.stage]?.[1] ?? ''}</span>
        </div>
      {/each}
    </div>
  </section>
{/if}
<section class="grid">
  <div class="panel">
    <div class="panel-title">环境</div>
    <div class="body">
      <div class="row"><span>当前系统代理</span><span>{state.net.proxyUnknown ? '未知' : state.net.proxyOn ? '开启' : '关闭'}</span></div>
      {#if state.net.proxyOn}
        <p class="note">系统代理例外决定哪些地址跳过代理。Clash 的 DIRECT 规则只决定收到连接后如何出站。启动器不会修改这些设置。</p>
      {/if}
      {#each state.net.notes ?? [] as note}
        <p class="note">{note}</p>
      {/each}
      <div class="row">
        <span class="muted">私服链路</span>
        <span class="tag" data-tone={state.net.loopbackOnly ? 'ok' : 'bad'}>
          {state.net.loopbackOnly ? 'loopback 字面量' : '不符合 loopback 设计'}
        </span>
      </div>
      {#if state.net.loopbackMsg}<p class="warn">{state.net.loopbackMsg}</p>{/if}
    </div>
  </div>

  <div class="panel">
    <div class="panel-title">端口</div>
    <div class="body">
      <div class="row">
        <span class="muted">TCP {state.config.httpPort}</span>
        <span class="tag" data-tone={state.ports.httpOpen ? 'ok' : undefined}>
          {state.ports.httpOpen ? `监听中 · PID ${state.ports.httpOwner}` : '未监听'}
        </span>
      </div>
      <div class="row">
        <span class="muted">UDP {state.config.gamePort}</span>
        <span class="tag" data-tone={state.ports.gameOpen ? 'ok' : undefined}>
          {state.ports.gameOpen ? `监听中 · PID ${state.ports.gameOwner}` : '未监听'}
        </span>
      </div>
      {#if state.ports.mismatch}
        <p class="warn">配置与服务端 Config.json 不一致</p>
      {/if}
      {#if state.ports.ownerMsg}
        <p class="warn">{state.ports.ownerMsg}</p>
      {/if}
    </div>
  </div>

  <div class="panel">
    <div class="panel-title">最近请求</div>
    <div class="body rows">
      <p class="muted">最近一份日志最多 120 条，可能包含之前的会话。</p>
      <div class="row"><span class="muted">redirect</span><span class="mono">{stats.redirect}</span></div>
      <div class="row"><span class="muted">tunnel</span><span class="mono">{stats.tunnel}</span></div>
      <div class="row"><span class="muted">passthrough</span><span class="mono">{stats.passthrough}</span></div>
    </div>
  </div>
</section>

<section class="panel">
  <div class="panel-title">
    请求日志
    <span class="dim mono">proxy-*.jsonl · 每 2 秒刷新</span>
  </div>
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>时间</th><th>方法</th><th>Host</th><th>路由</th><th>上游</th><th>TLS</th><th class="num">状态</th><th class="num">耗时</th>
        </tr>
      </thead>
      <tbody>
        {#if rows.length === 0}
          <tr><td colspan="8" class="empty">还没有请求记录。启动一次私服后这里会出现逐条链路。</td></tr>
        {:else}
          {#each rows.slice().reverse() as r}
            <tr>
              <td class="mono dim">{r.t ? r.t.slice(11, 19) : '—'}</td>
              <td class="mono">{r.method ?? '—'}</td>
              <td class="mono host" title={r.host ?? ''}>{r.host ?? '—'}</td>
              <td><span class="dot" data-tone={tone(r)} /> {r.route ?? '—'}</td>
              <td class="mono dim">{r.upstream ?? '—'}</td>
              <td class="mono dim">{r.tls ?? '—'}</td>
              <td class="num mono">{r.status || '—'}</td>
              <td class="num mono dim">{r.dur_ms != null ? `${r.dur_ms}ms` : '—'}</td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
</section>

<style>
  .record { display:grid; grid-template-columns: 160px 135px 1fr; gap:10px; padding:6px 0; line-height:1.55; }
  .record strong[data-tone="ok"] { color:var(--ok); }
  label { display: grid; gap: 6px; min-width: 0; }
  input { width: 100%; min-width: 0; user-select: text; }
  .head { margin: 0; }
  h3 { font-size: var(--text-md); font-weight: var(--weight-semibold); }
  .sub { margin-top: 5px; font-size: 13px; }

  .grid {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--layout-card-gap);
  }
  .body { padding: var(--layout-panel-pad); display: flex; flex-direction: column; gap: 8px; font-size: 13px; }
  .rows { gap: 9px; }
  .row { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 4px 12px; }
  @container diagnostics (max-width: 720px) {
    .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .grid > :first-child { grid-column: 1 / -1; }
    .record { grid-template-columns: minmax(0,1fr) auto; }
    .record span { grid-column: 1 / -1; }
  }
  @container diagnostics (max-width: 480px) {
    .grid { grid-template-columns: minmax(0,1fr); }
  }
  .note { color: var(--muted); font-size: 12.5px; line-height: 1.6; }
  .warn { margin-top: 4px; color: var(--warn); font-size: 12px; }

  .table-wrap { overflow: auto; max-height: calc(100vh - 420px); }
  table { width: 100%; border-collapse: collapse; font-size: 12.5px; }
  th {
    position: sticky;
    top: 0;
    background: var(--panel);
    text-align: left;
    font-weight: 500;
    color: var(--dim);
    padding: 9px 14px;
    border-bottom: 1px solid var(--line);
    white-space: nowrap;
  }
  td { padding: 7px 14px; border-bottom: 1px solid var(--line-soft); white-space: nowrap; }
  tr:last-child td { border-bottom: none; }
  .num { text-align: right; }
  .host { max-width: 240px; overflow: hidden; text-overflow: ellipsis; }
  .empty { color: var(--dim); text-align: center; padding: 26px; }
</style>


