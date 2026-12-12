<script lang="ts">
  import { api, errText } from '../lib/api'
  import type { State } from '../lib/types'

  export let stale = false
  export let state: State
  export let onRefresh: () => Promise<void>

  let message = ''
  let busy = false

  async function use(v: string) {
    if (busy) return
    busy = true
    try {
      message = await api.serverUse(v)
      await onRefresh()
    } catch (e) {
      message = errText(e)
    } finally {
      busy = false
    }
  }

  async function open() {
    try {
      message = await api.openFolder('server')
    } catch (e) {
      message = errText(e)
    }
  }

  $: rows = (state.servers ?? []).slice().sort((a, b) => b.name.localeCompare(a.name, 'zh-CN', { numeric: true }))
</script>

<header class="head">
  <div>
    <h1>服务端</h1>
    <p class="muted sub">同一份客户端只能对应一个版本。切换会在启动前与客户端版本做闸门。</p>
  </div>
  <button class="quiet" on:click={open}>打开目录</button>
</header>

{#if message}<div class="banner">{message}</div>{/if}

{#if state.serverRun?.mismatch}
  <div class="banner warn-banner">
    <strong>运行中的服务端与配置不一致</strong>
    <p>进程 PID {state.serverRun.pid} · {state.serverRun.dir || '路径未知'}</p>
    {#if state.serverRun.message}<p>{state.serverRun.message}</p>{/if}
    <p>启动前会被拒绝。先 <code>silverwolf-cli stop</code>，再切换版本。</p>
  </div>
{/if}

<section class="panel">
  <div class="panel-title">
    可用版本
    <span class="dim mono">{rows.length} 个</span>
  </div>
  <div class="table-wrap">
    <table>
      <thead>
        <tr><th>目录</th><th>声明支持</th><th class="num">HTTP</th><th class="num">UDP</th><th>数据库</th><th></th></tr>
      </thead>
      <tbody>
        {#each rows as r}
          <tr class:current={r.current}>
            <td class="mono">{r.name}</td>
            <td class="mono">{r.declared || '—'}</td>
            <td class="num mono">{r.httpPort || '—'}</td>
            <td class="num mono">{r.gamePort || '—'}</td>
            <td class="mono dim">{r.database || '—'}</td>
            <td class="act">
              {#if r.current}
                <span class="tag" data-tone="ok">当前</span>
              {:else}
                <button class="quiet small" disabled={busy || stale || state.running.sessionPhase === 'unknown' || state.running.server || state.running.game || state.running.session} on:click={() => use(r.name)}>切换</button>
              {/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan="6">没有找到可切换的服务端，请在设置中检查服务端目录。</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
</section>

<section class="grid">
  <div class="panel">
    <div class="panel-title">当前运行配置</div>
    <div class="body">
      <div class="row"><span class="muted">程序版本</span><span class="mono small-text">{state.server.version || '—'}</span></div>
      <div class="row"><span class="muted">声明支持</span><span class="mono">{state.declared || '—'}</span></div>
      <div class="row"><span class="muted">兼容判断</span><span class="tag" data-tone={state.compatible ? 'ok' : 'bad'}>{state.compatMsg}</span></div>
      <div class="row"><span class="muted">端口</span><span class="mono">TCP {state.ports.httpPort} / UDP {state.ports.gamePort}</span></div>
    </div>
  </div>

  <div class="panel">
    <div class="panel-title">私服链路</div>
    <div class="body">
      <div class="row"><span class="muted">根证书</span><span class="mono dim ellipsis" title={state.chain.caPath}>{state.chain.caPath || '未设置'}</span></div>
      <div class="row"><span class="muted">注入 DLL</span><span class="mono dim ellipsis" title={state.chain.hookDLL}>{state.chain.hookDLL || '未设置'}</span></div>
      <div class="row"><span class="muted">SRMI</span><span class="mono dim ellipsis" title={state.chain.srmiDir}>{state.chain.srmiDir || '未设置'}</span></div>
      <div class="row">
        <span class="muted">模型注入</span>
        <span class="tag" data-tone={state.chain.modsEnabled ? 'ok' : undefined}>
          {state.chain.modsEnabled ? `开 · ${state.chain.modCount} 个 mod` : '关'}
        </span>
      </div>
      {#if !state.chain.ready}<p class="warn">{state.chain.problem}</p>{/if}
    </div>
  </div>
</section>

<style>
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 24px;
    margin-bottom: 24px;
  }
  h1 { font-size: 26px; font-weight: 600; }
  .sub { margin-top: 5px; font-size: 13px; }

  .banner {
    margin-bottom: 18px;
    padding: 11px 15px;
    border: 1px solid var(--line);
    background: var(--panel);
    border-radius: var(--r-sm);
    color: var(--muted);
    font-size: 13px;
    white-space: pre-wrap;
  }

  .table-wrap { overflow: auto; }
  table { width: 100%; border-collapse: collapse; font-size: 13px; }
  th {
    text-align: left;
    font-weight: 500;
    color: var(--dim);
    padding: 9px 16px;
    border-bottom: 1px solid var(--line);
    white-space: nowrap;
  }
  td { padding: 10px 16px; border-bottom: 1px solid var(--line-soft); white-space: nowrap; }
  tr:last-child td { border-bottom: none; }
  tr.current td { background: var(--color-brand-softer); }
  .num { text-align: right; }
  .act { text-align: right; }
  .small { padding: 4px 10px; font-size: 12px; }

  .grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
    margin-top: 20px;
  }
  .body { padding: 16px; display: flex; flex-direction: column; gap: 9px; font-size: 13px; }
  .row { display: flex; justify-content: space-between; align-items: center; gap: 16px; }
  .small-text { font-size: 11.5px; }
  .ellipsis { max-width: 300px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .warn { color: var(--warn); font-size: 12px; }
</style>



