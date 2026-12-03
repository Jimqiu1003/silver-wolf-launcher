<script lang="ts">
  import { onMount, onDestroy } from 'svelte'
  import { api } from '../lib/api'
  import type { ProxyRow, State } from '../lib/types'

  export let state: State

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
    timer = setInterval(load, 2000)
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
    <p class="muted sub">私服链路只使用 loopback 字面量地址，不读写 Clash 配置，不跟随系统代理。</p>
  </div>
</header>

<section class="grid">
  <div class="panel">
    <div class="panel-title">环境</div>
    <div class="body">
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
        <span class="muted">TCP {state.ports.httpPort}</span>
        <span class="tag" data-tone={state.ports.httpOpen ? 'ok' : undefined}>
          {state.ports.httpOpen ? `监听中 · PID ${state.ports.httpOwner}` : '未监听'}
        </span>
      </div>
      <div class="row">
        <span class="muted">UDP {state.ports.gamePort}</span>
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
    <div class="panel-title">本次请求</div>
    <div class="body rows">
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
  .head { margin-bottom: 24px; }
  h3 { font-size: 26px; font-weight: 600; }
  .sub { margin-top: 5px; font-size: 13px; }

  .grid {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 16px;
    margin-bottom: 20px;
  }
  .body { padding: 16px; display: flex; flex-direction: column; gap: 8px; font-size: 13px; }
  .rows { gap: 9px; }
  .row { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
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


