<script lang="ts">
  import { api, errText } from '../lib/api'
  import ServerConsole from '../components/ServerConsole.svelte'
  import type { ServerUpdateStatus, State } from '../lib/types'

  export let stale = false
  export let state: State
  export let onRefresh: () => Promise<void>

  let message = ''
  let busy = false
  let testing = false, showLogs = false
  let testReport = ''
  let testFailed = false

  async function testServer() {
    if (testing || updating || busy || testBlockReason) return
    testing = true
    testFailed = false
    testReport = ''
    try {
      testReport = await api.testLocalServer()
    } catch (err) {
      testFailed = true
      testReport = errText(err)
    } finally {
      testing = false
      await onRefresh()
    }
  }

  // ── 服务端正式服更新（GitHub Releases 的 prod-* 通道）────────────────
  // 与「启动器更新」分开：服务端没有签名清单，校验依赖 GitHub 资产摘要。
  const EMPTY_UPDATE: ServerUpdateStatus = {
    checkedAt: '', current: '', latest: '', tag: '', available: false, installed: false,
    url: '', notes: '', published: '', assetName: '', assetUrl: '', size: 0, sha256: '', error: '',
  }
  let checkingUpdate = false
  let updating = false
  let updateMsg = ''
  let updateTone: '' | 'ok' | 'bad' = ''

  $: su = state.serverUpdate ?? EMPTY_UPDATE
  $: srvDl = state.serverUpdateDownload
  $: updateBlocked = testing || stale || state.running.session || state.running.sessionPhase === 'unknown' || state.running.server || state.running.game
  $: updateBlockReason = stale ? '状态已过期，请刷新后再更新服务端。'
    : state.running.session || state.running.sessionPhase === 'unknown' ? '会话进行中或状态未知，结束后才能更新服务端。'
    : state.running.server ? '服务端正在运行，请先停止再更新。'
    : state.running.game ? '游戏正在运行，请先退出再更新。'
    : ''
  $: testBlockReason = testing ? '正在测试当前服务端'
    : updateBlocked ? '请刷新状态并确认游戏、服务端和会话均已退出。'
    : !state.client.ready || !state.server.ready ? '请先配置完整的客户端与服务端。'
    : !state.compatible ? '无法确认版本兼容，请核对客户端与服务端。'
    : state.ports.mismatch ? state.ports.mismatchMsg || '请先核对服务端端口。'
    : !state.net.loopbackOnly ? '请先确认服务端仅监听本机。'
    : ''
  $: updatePct = srvDl && srvDl.total > 0 ? Math.min(100, Math.round((srvDl.done / srvDl.total) * 100)) : 0
  $: updateStage = !srvDl ? ''
    : srvDl.stage === 'downloading' ? `正在下载服务端 ${su.latest || ''}`
    : srvDl.stage === 'verifying' ? '正在校验 SHA-256'
    : srvDl.stage === 'extracting' ? '正在解压到 Sandbox'
    : srvDl.stage === 'bootstrapping' ? '正在首次初始化服务端（生成配置与回环绑定）'
    : srvDl.stage === 'switching' ? '正在切换服务端配置'
    : '正在处理'

  function fmtMB(n: number): string {
    return `${(n / (1024 * 1024)).toFixed(1)} MB`
  }

  function since(iso: string): string {
    if (!iso || iso.startsWith('0001-01-01')) return ''
    const t = new Date(iso).getTime()
    if (!Number.isFinite(t)) return ''
    const min = Math.floor((Date.now() - t) / 60000)
    if (min < 1) return '刚刚'
    if (min < 60) return `${min} 分钟前`
    const h = Math.floor(min / 60)
    if (h < 24) return `${h} 小时前`
    return new Date(t).toLocaleDateString()
  }

  async function checkUpdate() {
    if (checkingUpdate || updating) return
    checkingUpdate = true
    updateMsg = '正在查询上游正式服发布…'
    updateTone = ''
    try {
      const st = await api.checkServerUpdate()
      await onRefresh()
      if (st.error) {
        updateMsg = `检查失败：${st.error}`
        updateTone = 'bad'
      } else {
        updateMsg = st.available
          ? `上游最新正式服 ${st.latest}（当前 ${st.current || '未知'}）`
          : `已是最新正式服 ${st.latest}`
        updateTone = 'ok'
      }
    } catch (e) {
      updateMsg = `检查失败：${errText(e)}`
      updateTone = 'bad'
    } finally {
      checkingUpdate = false
    }
  }

  async function installUpdate() {
    if (updating || checkingUpdate || updateBlocked || !su.available) return
    updating = true
    updateMsg = su.installed ? `正在切换到 ${su.latest}…` : `正在下载并更新到 ${su.latest}…`
    updateTone = ''
    try {
      const p = await api.installServerUpdate()
      await onRefresh()
      updateMsg = p.message || '服务端已更新'
      updateTone = p.stage === 'error' ? 'bad' : 'ok'
    } catch (e) {
      updateMsg = errText(e)
      updateTone = 'bad'
    } finally {
      updating = false
    }
  }
  async function use(v: string) {
    if (busy || testing) return
    busy = true
    try {
      message = await api.serverUse(v)
      testReport = ''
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

<header class="page-tools">
  <p class="page-description">切换服务端前，请先退出游戏并核对客户端版本。</p>
  <button class="quiet" aria-expanded={showLogs} on:click={()=>showLogs=!showLogs}>{showLogs?'收起日志':'服务器日志'}</button>
  <button class="quiet" on:click={open}>打开目录</button>
  <button class="primary" on:click={testServer} disabled={busy || updating || !!testBlockReason}
    title={testBlockReason || '仅启动所选本机服务端，验证端口和调度后正常停服，不启动游戏'}>
    {testing ? '测试中…' : '测试服务端'}
  </button>
</header>

{#if testing || testReport}
  <div class="banner" role="status" class:warn={testFailed}>
    {testing ? '正在验证本机端口、初始化与调度，完成后自动停服。不会启动游戏。' : testReport}
  </div>
{/if}
{#if showLogs}
  {#key state.server.path}<div class="panel"><ServerConsole read={api.serverLog}/></div>{/key}
{/if}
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
                <button class="quiet small" disabled={busy || testing || stale || state.running.sessionPhase === 'unknown' || state.running.server || state.running.game || state.running.session} on:click={() => use(r.name)}>切换</button>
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

<section class="panel" aria-labelledby="server-update-title">
  <div class="panel-title">
    <span id="server-update-title">正式服更新</span>
    <span class="dim mono">{since(su.checkedAt) ? `上次检查 ${since(su.checkedAt)}` : '尚未检查'}</span>
  </div>
  <div class="body update-body">
    <div class="row">
      <span class="muted">当前配置</span>
      <span class="mono">{su.current || state.declared || '未知'}</span>
    </div>
    <div class="row">
      <span class="muted">上游最新正式服</span>
      <span class="mono">
        {#if su.latest}
          {#if su.url}<a href={su.url} target="_blank" rel="noreferrer">{su.latest}</a>{:else}{su.latest}{/if}
          {#if su.installed}<span class="tag installed" data-tone="ok">已安装</span>{/if}
        {:else}
          <span class="dim">未检查</span>
        {/if}
      </span>
    </div>
    {#if su.error}<p class="warn" role="alert">检查失败：{su.error}</p>{/if}

    {#if srvDl}
      <div class="progress" aria-live="polite">
        <div class="progress-head">
          <span>{updateStage}</span>
          {#if srvDl.stage === 'downloading' && srvDl.total > 0}
            <span class="mono">{fmtMB(srvDl.done)} / {fmtMB(srvDl.total)} · {updatePct}%</span>
          {/if}
        </div>
        <div
          class="bar"
          role="progressbar"
          aria-label="服务端更新进度"
          aria-valuemin="0"
          aria-valuemax="100"
          aria-valuenow={srvDl.stage === 'downloading' ? updatePct : 100}
          data-indeterminate={srvDl.stage !== 'downloading'}
        >
          <i style:width={`${srvDl.stage === 'downloading' ? updatePct : 100}%`}></i>
        </div>
      </div>
    {:else}
      <div class="update-actions">
        <button class="quiet" on:click={checkUpdate} disabled={checkingUpdate || updating} aria-busy={checkingUpdate}>
          {checkingUpdate ? '检查中…' : '检查服务端更新'}
        </button>
        {#if su.available && su.latest}
          <button class="primary" on:click={installUpdate} disabled={updating || checkingUpdate || updateBlocked} aria-busy={updating}>
            {updating ? '更新中…' : su.installed ? `切换到 ${su.latest}` : `下载并更新到 ${su.latest}`}
          </button>
        {/if}
      </div>
    {/if}
    {#if updateBlockReason}<p class="hint">{updateBlockReason}</p>{/if}
    {#if updateMsg}<div class="banner" data-tone={updateTone} role="status">{updateMsg}</div>{/if}
    {#if !su.available && su.latest && !su.error && !updateMsg}
      <p class="hint">当前配置指向的服务端已是正式服 {su.latest}。</p>
    {/if}
    <p class="hint">
      从 GitHub Releases 的 prod-* 正式服发布下载 win-x64.zip，按资产 SHA-256 校验后解压到服务端目录旁的
      March7thHoney-版本号，再切换配置；旧版本目录保留，可随时切回。
    </p>
  </div>
</section>

<style>

  .banner {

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

  }
  .body { padding: 16px; display: flex; flex-direction: column; gap: 9px; font-size: 13px; }
  .row { display: flex; justify-content: space-between; align-items: center; gap: 16px; }
  .small-text { font-size: 11.5px; }
  .ellipsis { max-width: 300px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .warn { color: var(--warn); font-size: 12px; }
  .update-body { gap: 12px; }
  .update-actions { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
  .installed { margin-left: 8px; font-size: 11px; }
  .hint { color: var(--dim); font-size: 12px; line-height: 1.6; }

  .banner[data-tone='bad'] { border-color: var(--color-danger-border); color: var(--color-danger); }
  .banner[data-tone='ok'] { border-color: var(--color-success-border); }
  .progress { display: flex; flex-direction: column; gap: 8px; }
  .progress-head { display: flex; justify-content: space-between; gap: 12px; font-size: 12px; color: var(--muted); }
  .bar { height: 4px; border-radius: 999px; background: var(--line); overflow: hidden; }
  .bar > i { display: block; height: 100%; background: var(--color-brand); transition: width 0.3s ease; }
  .bar[data-indeterminate='true'] > i { width: 32% !important; animation: sway 1.4s ease infinite; }
  @keyframes sway { 0% { transform: translateX(-60%); } 100% { transform: translateX(320%); } }
  @media (prefers-reduced-motion: reduce) {
    .bar > i { animation: none; transition: none; }
  }
  @container workspace (max-width: 760px) {
    .grid { grid-template-columns: minmax(0,1fr); }
    .row { flex-wrap: wrap; }
    .ellipsis { max-width: 100%; }
  }
</style>



