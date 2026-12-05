<script lang="ts">
  import { api, errText } from '../lib/api'
  import { deriveUpdateView } from '../lib/update'
  import type { State } from '../lib/types'

  export let state: State
  export let onRefresh: () => Promise<void>

  // ── 本程序自更新 ──────────────────────────────────────
  let checking = false
  let checkMsg = ''

  async function checkUpdate() {
    if (checking) return
    checking = true
    checkMsg = '正在查询上游…'
    try {
      const st = await api.checkUpdate()
      await onRefresh()
      checkMsg = st.error ? `检查失败：${st.error}` : '已查询上游版本'
    } catch (e) {
      checkMsg = errText(e)
    } finally {
      checking = false
    }
  }

  $: up = state.update
  let busy = ''
  let actionMsg = ''
  let progress: { stage: string; message: string } | null = null

  // 按钮可点与否统一由 deriveUpdateView 决定，后端另有同样的拦截
  $: updateView = deriveUpdateView({
    status: up,
    // 已下载待应用的版本由后端快照给出。之前这里没传 staged，
    // 于是「应用并重启」永远判定为不可点——自更新在界面上走不完。
    staged: state.updateStaged,
    sessionActive: !!state.running?.session,
    sessionUnknown: state.running?.sessionPhase === 'unknown',
    busy: !!busy || checking,
    trustConfigured: !!state.updateTrustConfigured,
  })

  async function run(action: 'download' | 'apply' | 'rollback') {
    if (busy) return
    busy = action
    actionMsg = ''
    progress = null
    try {
      const p =
        action === 'download'
          ? await api.downloadUpdate()
          : action === 'apply'
            ? await api.applyUpdate()
            : await api.rollbackUpdate()
      progress = { stage: p.stage || '', message: p.message || '' }
      actionMsg = p.message || p.stage || ''
    } catch (e) {
      actionMsg = errText(e)
    } finally {
      busy = ''
    }
  }

</script>

<button class="quiet" on:click={checkUpdate} disabled={checking || !!busy}>
      {checking ? '查询中…' : '检查本程序更新'}
</button>
<div class="update-bar" data-tone={up?.error ? 'bad' : up?.available ? 'accent' : 'ok'}>
  <span class="dot" data-tone={up?.error ? 'bad' : up?.available ? 'warn' : 'ok'} aria-hidden="true" />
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
  {#if up?.checkedAt && !up.checkedAt.startsWith('0001-01-01')}
    <span class="dim">上次检查 {new Date(up.checkedAt).toLocaleString()}</span>
  {/if}
  {#if checkMsg}<span class="dim">{checkMsg}</span>{/if}
</div>

<section class="panel">
  <div class="panel-title">更新</div>
  <div class="body">
    {#if up?.available}
      <p class="line">
        可更新到 <b class="mono">{up.latest}</b>。下载后会先用 <span class="mono">checksums.txt</span>
        校验，不符即丢弃；替换由新版本自己完成，旧文件保留为 <span class="mono">.old</span>。
      </p>
      <div class="row-btns">
        <button class="quiet" disabled={!updateView.canDownload} on:click={() => run('download')}>
          {busy === 'download' ? '下载中…' : '下载并校验'}
        </button>
        <button disabled={!updateView.canApply} on:click={() => run('apply')}>
          {busy === 'apply' ? '应用更新…' : '应用并重启'}
        </button>
        <button class="quiet" disabled={!updateView.canRollback} on:click={() => run('rollback')}>
          回退上一版
        </button>
      </div>
    {:else}
      <p class="line dim">
        当前没有可用更新。仍可回退到上一版（如果存在 <span class="mono">.old</span> 备份）。
      </p>
      <div class="row-btns">
        <button class="quiet" disabled={!updateView.canRollback} on:click={() => run('rollback')}>
          回退上一版
        </button>
      </div>
    {/if}
    {#if updateView.reason}<p class="line msg">{updateView.reason}</p>{/if}
    {#if progress}
      <p class="line" data-role="progress">
        阶段：<span class="mono">{progress.stage || '—'}</span>
        {#if progress.message} · {progress.message}{/if}
      </p>
    {:else if actionMsg}
      <p class="line msg">{actionMsg}</p>
    {/if}
  </div>
</section>

<style>
  .update-bar {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    margin-bottom: 16px;
    padding: 10px 14px;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-control);
    background: var(--color-base-bg);
    font-size: 12.5px;
    color: var(--color-text-secondary);
  }
  .update-bar[data-tone='bad'] { border-color: var(--color-danger-border); }
  .update-bar[data-tone='accent'] { border-color: var(--color-border-brand); }
  .update-bar a { color: var(--color-brand); text-decoration: none; }
  .update-bar a:hover { text-decoration: underline; }
  .update-bar b { color: var(--color-text); font-weight: 600; }
  .dot { width: 6px; height: 6px; border-radius: var(--radius-pill); flex: none; }
  .dot[data-tone='ok'] { background: var(--color-success); }
  .dot[data-tone='warn'] { background: var(--color-warning); }
  .dot[data-tone='bad'] { background: var(--color-danger); }

  .body { padding: 14px 16px; }
  .line { font-size: 12.5px; color: var(--color-text-secondary); line-height: 1.7; margin-bottom: 12px; }
  .line.msg { color: var(--color-warning); }
  .row-btns { display: flex; gap: 8px; flex-wrap: wrap; }
</style>
