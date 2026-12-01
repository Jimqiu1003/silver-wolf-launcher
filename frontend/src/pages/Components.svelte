<script lang="ts">
  import { api, errText } from '../lib/api'
  import { deriveUpdateView } from '../lib/update'
  import type { State } from '../lib/types'

  export let state: State

  let checking = false
  let checkMsg = ''

  async function checkUpdate() {
    if (checking) return
    checking = true
    checkMsg = '正在查询上游…'
    try {
      const st = await api.checkUpdate()
      checkMsg = st.error ? `检查失败：${st.error}` : ''
    } catch (e) {
      checkMsg = errText(e)
    } finally {
      checking = false
    }
  }

  $: up = state.update
  // 按钮可点与否统一由 deriveUpdateView 决定，后端另有同样的拦截
  $: view = deriveUpdateView({
    status: up,
    sessionActive: !!state.running?.session,
    sessionUnknown: state.running?.sessionPhase === 'unknown',
    busy: !!busy,
    trustConfigured: !!state.updateTrustConfigured,
  })

  const kindLabel: Record<string, string> = {
    self: '本程序',
    external: '外部',
    generated: '生成物',
  }

  const statusLabel: Record<string, string> = {
    ok: '正常',
    update: '可更新',
    unknown: '未比对',
    warning: '需注意',
    missing: '缺失',
  }

  function tone(status: string): string {
    if (status === 'ok') return 'ok'
    if (status === 'update') return 'warn'
    if (status === 'unknown' || status === 'warning') return 'warn'
    return 'bad'
  }

  let checkingComps = false
  let busy = ''
  let actionMsg = ''

  async function run(action: 'download' | 'apply' | 'rollback') {
    if (busy) return
    busy = action
    actionMsg = ''
    try {
      const p =
        action === 'download'
          ? await api.downloadUpdate()
          : action === 'apply'
            ? await api.applyUpdate()
            : await api.rollbackUpdate()
      actionMsg = p.message || p.stage
    } catch (e) {
      actionMsg = errText(e)
    } finally {
      busy = ''
    }
  }

  async function checkComponents() {
    if (checkingComps) return
    checkingComps = true
    try {
      await api.checkComponents()
    } catch (e) {
      checkMsg = errText(e)
    } finally {
      checkingComps = false
    }
  }

  $: rows = state.components ?? []
</script>

<header class="head">
  <div>
    <h1>组件</h1>
    <p class="muted sub">
      启动器由哪些东西组成、各自本地是什么版本。外部程序只做登记，不代为下载。
    </p>
  </div>
  <div class="actions">
    <button class="quiet" on:click={checkUpdate} disabled={checking}>
      {checking ? '查询中…' : '检查本程序更新'}
    </button>
    <button class="quiet" on:click={checkComponents} disabled={checkingComps}>
      {checkingComps ? '查询中…' : '检查外部组件'}
    </button>
  </div>
</header>

<div class="update-bar" data-tone={up?.error ? 'bad' : up?.available ? 'accent' : 'ok'}>
  <span class="dot" data-tone={up?.error ? 'bad' : up?.available ? 'warn' : 'ok'} />
  {#if up?.error}
    <span>更新检查失败：{up.error}</span>
  {:else if up?.available}
    <span>发现新版本 <b class="mono">{up.latest}</b>，当前 {up.current}</span>
    {#if up.url}<a href={up.url} target="_blank" rel="noreferrer">查看发布说明</a>{/if}
  {:else if up?.latest}
    <span>已是最新（上游 <span class="mono">{up.latest}</span>，本地 <span class="mono">{up.current}</span>）</span>
  {:else}
    <span>尚未检查过上游版本</span>
  {/if}
  {#if checkMsg}<span class="dim">{checkMsg}</span>{/if}
</div>

<section class="panel">
  <div class="panel-title">更新</div>
  <div class="body update-body">
    {#if up?.available}
      <p class="line">
        可更新到 <b class="mono">{up.latest}</b>。下载后会先用 <span class="mono">checksums.txt</span>
        校验，不符即丢弃；替换由新版本自己完成，旧文件保留为 <span class="mono">.old</span>。
      </p>
      <div class="row-btns">
        <button class="quiet" disabled={!view.canDownload} on:click={() => run('download')}>
          {busy === 'download' ? '下载中…' : '下载并校验'}
        </button>
        <button disabled={!view.canApply} on:click={() => run('apply')}>
          {busy === 'apply' ? '应用更新…' : '应用并重启'}
        </button>
        <button class="quiet" disabled={!view.canRollback} on:click={() => run('rollback')}>回退上一版</button>
      </div>
    {:else}
      <p class="line dim">
        当前没有可用更新。仍可回退到上一版（如果存在 <span class="mono">.old</span> 备份）。
      </p>
      <div class="row-btns">
        <button class="quiet" disabled={!view.canRollback} on:click={() => run('rollback')}>回退上一版</button>
      </div>
    {/if}
    {#if view.reason}<p class="line msg">{view.reason}</p>{/if}
    {#if actionMsg}<p class="line msg">{actionMsg}</p>{/if}
  </div>
</section>

<section class="panel">
  <div class="panel-title">
    登记表
    <span class="dim mono">internal/components/components.json</span>
  </div>
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>组件</th>
          <th>类型</th>
          <th>本地版本</th>
          <th>上游最新</th>
          <th>状态</th>
          <th>来源</th>
        </tr>
      </thead>
      <tbody>
        {#each rows as r}
          <tr>
            <td>
              <div class="name">{r.name}</div>
              {#if r.note}<div class="note">{r.note}</div>{/if}
            </td>
            <td class="mono dim">{kindLabel[r.kind] ?? r.kind}</td>
            <td class="mono ver">{r.localVersion || '—'}</td>
            <td class="mono ver">
              {#if r.latestVersion}
                {#if r.latestUrl}
                  <a href={r.latestUrl} target="_blank" rel="noreferrer">{r.latestVersion}</a>
                {:else}
                  {r.latestVersion}
                {/if}
              {:else}
                <span class="dim">—</span>
              {/if}
            </td>
            <td>
              <span class="tag" data-tone={tone(r.status)}>{statusLabel[r.status] ?? r.status}</span>
              {#if r.message}<div class="note msg">{r.message}</div>{/if}
            </td>
            <td class="mono dim src" title={r.localPath || r.source}>{r.source}</td>
          </tr>
        {/each}
        {#if rows.length === 0}
          <tr><td colspan="6" class="empty">没有读到组件登记表。</td></tr>
        {/if}
      </tbody>
    </table>
  </div>
</section>

<p class="foot">
  上游最新版本的比对属于下一步（自更新检测）。现在这一页只反映本地真实状态。
</p>

<style>
  .actions { display: flex; gap: 8px; flex: none; }
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 24px;
    margin-bottom: 24px;
  }
  h1 { font-size: 26px; font-weight: 600; }
  .sub { margin-top: 5px; font-size: 13px; }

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
  td { padding: 11px 16px; border-bottom: 1px solid var(--line-soft); vertical-align: top; }
  tr:last-child td { border-bottom: none; }

  .name { color: var(--text); }
  .note { margin-top: 3px; font-size: 11.5px; color: var(--dim); line-height: 1.5; }
  .msg { color: var(--warn); }
  .ver { font-size: 12px; word-break: break-all; max-width: 260px; }
  .src { max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  td.mono.dim { white-space: nowrap; }
  .empty { color: var(--dim); text-align: center; padding: 26px; }

  .foot { margin-top: 16px; font-size: 12px; color: var(--dim); }
  .ver a { color: var(--accent); text-decoration: none; }
  .ver a:hover { text-decoration: underline; }

  .update-bar {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 16px;
    padding: 10px 14px;
    border: 1px solid var(--line);
    border-radius: var(--r-sm);
    background: var(--panel);
    font-size: 12.5px;
    color: var(--muted);
  }
  .update-bar[data-tone='bad'] { border-color: var(--color-danger-border); }
  .update-bar[data-tone='accent'] { border-color: var(--color-border-brand); }
  .update-bar a { color: var(--accent); text-decoration: none; }
  .body { padding: 14px 16px; }
  .line { font-size: 12.5px; color: var(--muted); line-height: 1.7; margin-bottom: 12px; }
  .line.msg { color: var(--warn); margin: 12px 0 0; }
  .row-btns { display: flex; gap: 8px; flex-wrap: wrap; }
  .update-bar a:hover { text-decoration: underline; }
  .update-bar b { color: var(--text); font-weight: 600; }
</style>







