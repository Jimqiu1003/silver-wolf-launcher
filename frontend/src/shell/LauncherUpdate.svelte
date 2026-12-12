<script lang="ts">
  import { api, errText } from '../lib/api'
  import { deriveUpdateView } from '../lib/update'
  import type { State } from '../lib/types'

  export let state: State
  export let restartBlock = ''
  export let visible = true
  export let onRefresh: () => Promise<void>

  // ── 本程序自更新 ──────────────────────────────────────
  let checking = false
  let checkMsg = ''

  async function checkUpdate() {
    if (checking || busy) return
    confirm = null
    checking = true
    checkMsg = '正在查询上游…'
    try {
      const st = await api.checkUpdate()
      await onRefresh()
      checkMsg = st.error ? '检查失败' : ''
    } catch (e) {
      checkMsg = errText(e)
    } finally {
      checking = false
    }
  }

  $: up = state.update
  let busy = ''
  let actionMsg = ''
  let actionTone: 'ok' | 'bad' | '' = ''
  let progress: { stage: string; message: string } | null = null

  // 应用/回退都会让程序退出并重启，误触的代价很高——先确认再动手。
  let confirm: 'apply' | 'rollback' | null = null
  let confirmedVersion = ''
  $: if (!visible || restartBlock || (confirm === 'apply' && confirmedVersion !== state.updateStaged?.version)) confirm = null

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

  $: dl = state.updateDownload
  $: downloadPct =
    dl && dl.total > 0 ? Math.min(100, Math.round((dl.done / dl.total) * 100)) : 0

  function fmtMB(n: number): string {
    if (!n || n <= 0) return '0 MB'
    // 一位小数就够看清进度；两个数字位数一致，跳动时不会左右抖。
    return `${(n / (1024 * 1024)).toFixed(1)} MB`
  }

  // 相对时间：更新面板里精确到秒没有意义，只会挤占横向空间。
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

  $: statusLine = up?.error && !state.updateStaged
    ? '更新检查失败'
    : dl
      ? dl.stage === 'verifying'
        ? '正在校验签名并解压'
        : `正在下载 ${up?.latest ?? '新版本'}`
      : state.updateStaged
        ? `${state.updateStaged.version} 已下载，等待应用`
        : up?.available
          ? `有新版本 ${up.latest}`
          : up?.latest
            ? '已是最新版本'
            : '还没检查过上游'

  // 会话占用时即使包已就绪也不可应用：状态点跟着降级，避免"绿点 + 黄警告"打架。
  $: blocked = !!state.running?.session || state.running?.sessionPhase === 'unknown'

  $: statusTone = up?.error
    ? 'bad'
    : dl
      ? 'brand'
      : blocked
        ? 'warn'
        : state.updateStaged
          ? 'ok'
          : up?.available
            ? 'warn'
            : 'ok'

  $: metaLine = up?.error && !state.updateStaged
    ? '检查通道可能被网络挡住，稍后重试即可'
    : dl
      ? dl.stage === 'verifying'
        ? '校验通过即可应用，不会重复下载'
        : `${fmtMB(dl.done)} / ${dl.total > 0 ? fmtMB(dl.total) : '未知大小'}${
            dl.total > 0 ? ` · ${downloadPct}%` : ''
          }`
      : state.updateStaged
        ? `${state.updateStaged.signed && state.updateStaged.verified ? '已验签（Ed25519）' : '校验未完成'} · 当前 ${state.version}`
        : up?.latest
          ? `当前 ${state.version} · 上次检查 ${since(up.checkedAt) || '刚刚'}`
          : `当前 ${state.version} · 更新从 GitHub Releases 获取`

  async function run(action: 'download' | 'apply' | 'rollback') {
    if (busy || checking) return
    if (action === 'apply' && (restartBlock || !updateView.canApply || confirmedVersion !== state.updateStaged?.version)) return
    if (action === 'rollback' && (restartBlock || !updateView.canRollback || !state.canRollback)) return
    busy = action
    actionMsg = ''
    actionTone = ''
    progress = null
    confirm = null
    try {
      const p =
        action === 'download'
          ? await api.downloadUpdate()
          : action === 'apply'
            ? await api.applyUpdate()
            : await api.rollbackUpdate()
      progress = { stage: p.stage || '', message: p.message || '' }
      actionMsg = p.message || p.stage || ''
      actionTone = p.stage === 'error' ? 'bad' : 'ok'
    } catch (e) {
      actionMsg = errText(e)
      actionTone = 'bad'
    } finally {
      if (action === 'download') await onRefresh()
      busy = ''
    }
  }
</script>

<div class="upd">
  <div class="status" data-tone={statusTone}>
    <span class="dot" data-tone={statusTone} aria-hidden="true" />
    <div class="status-text">
      <p class="head" aria-live="polite">{statusLine}</p>
      <p class="meta">{metaLine}</p>
    </div>
    <button
      class="link"
      on:click={checkUpdate}
      disabled={checking || !!busy}
      aria-describedby="update-check-note"
    >
      {checking ? '检查中…' : '重新检查'}
    </button>
  </div>

  {#if dl}
    <div class="progress" data-stage={dl.stage}>
      <div
        class="bar"
        role="progressbar"
        aria-label="更新包下载进度"
        aria-valuemin="0"
        aria-valuemax="100"
        aria-valuenow={dl.stage === 'verifying' ? 100 : downloadPct}
        data-indeterminate={dl.total <= 0 && dl.stage === 'downloading'}
      >
        <i style:width={`${dl.stage === 'verifying' ? 100 : downloadPct}%`}></i>
      </div>
    </div>
  {/if}

  {#if confirm}
    <div class="confirm" role="alertdialog" aria-labelledby="confirm-q">
      <p id="confirm-q">
        {confirm === 'apply'
          ? `应用 ${confirmedVersion} 后程序会退出并自动重启。现在继续吗？`
          : '回退会把程序换回上一版并重启。现在继续吗？'}
      </p>
      <div class="actions">
        <button
          class="primary"
          on:click={() => {
            if (confirm) run(confirm)
          }}
          disabled={!!busy || !!restartBlock || (confirm === 'apply' ? !updateView.canApply : !updateView.canRollback || !state.canRollback)}
        >
          {confirm === 'apply' ? '确认应用并重启' : '确认回退'}
        </button>
        <button class="quiet" on:click={() => (confirm = null)} disabled={!!busy}>取消</button>
      </div>
    </div>
  {:else}
    <div class="actions">
      {#if up?.available && !state.updateStaged && !dl}
        <button
          class="primary"
          on:click={() => run('download')}
          disabled={!updateView.canDownload}
        >
          {busy === 'download' ? '下载中…' : '下载并校验'}
        </button>
      {/if}
      {#if state.updateStaged}
        <button
          class="primary"
          on:click={() => { confirmedVersion = state.updateStaged?.version ?? ''; confirm = 'apply' }}
          disabled={!!restartBlock || !updateView.canApply}
        >
          应用并重启
        </button>
      {/if}
      {#if state.canRollback}
        <button
          class="link"
          on:click={() => (confirm = 'rollback')}
          disabled={!!restartBlock || !!busy || !updateView.canRollback}
        >
          回退上一版
        </button>
      {/if}
    </div>
  {/if}

  {#if restartBlock}
    <p class="note" data-tone="warn">{restartBlock}</p>
  {/if}
  {#if updateView.reason && updateView.phase !== 'idle'}
    <p class="note" data-tone="warn">{updateView.reason}</p>
  {/if}

  {#if progress}
    <p class="note" data-tone={actionTone === 'bad' ? 'bad' : 'ok'} aria-live="polite">
      阶段：<span class="mono">{progress.stage || '—'}</span>
      {#if progress.message} · {progress.message}{/if}
    </p>
  {:else if actionMsg}
    <p class="note" data-tone={actionTone === 'bad' ? 'bad' : 'ok'} aria-live="polite">
      {actionMsg}
    </p>
  {/if}

  {#if checkMsg && !checking && !up?.error}
    <p class="note" data-tone="bad" role="alert">{checkMsg}</p>
  {/if}
  {#if !up?.error && !checkMsg && !busy}
    <details class="tech">
      <summary>这次替换做了什么</summary>
      <div class="tech-body">
        <p>
          下载完成后先比对 <span class="mono">checksums.txt</span> 的 SHA-256，再用内置的
          Ed25519 公钥验证 <span class="mono">manifest.sig</span>。任何一项不符就整包丢弃，
          不会留下半成品。
        </p>
        <p>
          替换由新版本自己完成：旧程序退出后改名 <span class="mono">.old</span>，新文件就位再拉起。
          起不来可以回退，失败不会留下一个没有主程序的目录。
        </p>
        <p id="update-check-note" class="dim">
          没有新版本时，检查结果缓存 6 小时，避免反复请求上游。
        </p>
      </div>
    </details>
  {/if}
</div>

<style>
  .upd {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }

  /* ── 状态行：整块只有一个焦点句 ── */
  .status {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    padding: var(--space-3) var(--space-4);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-control);
    background: var(--color-base-bg);
  }
  .status[data-tone='bad'] {
    border-color: var(--color-danger-border);
    background: var(--color-danger-soft);
  }
  /* 「有新版本」「正在下载」都是正常状态：只让圆点带色，
     整块铺警告底色会读成"出事了"。 */

  .dot {
    width: 6px;
    height: 6px;
    margin-top: 7px;
    border-radius: var(--radius-pill);
    flex: none;
    background: var(--color-text-muted);
  }
  .dot[data-tone='ok'] { background: var(--color-success); }
  .dot[data-tone='warn'] { background: var(--color-warning); }
  .dot[data-tone='bad'] { background: var(--color-danger); }
  .dot[data-tone='brand'] { background: var(--color-brand); }

  .status-text {
    flex: 1;
    min-width: 0;
  }
  .head {
    font-size: var(--text-base);
    font-weight: var(--weight-semibold);
    color: var(--color-text);
    line-height: var(--leading-tight);
    word-break: break-word;
  }
  .meta {
    margin-top: var(--space-1);
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    line-height: var(--leading-normal);
  }

  /* 次要动作用文字按钮：不与主操作抢注意力 */
  .link {
    flex: none;
    border: 0;
    background: none;
    padding: var(--space-1) var(--space-2);
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
    border-radius: var(--radius-control);
    min-height: 28px;
  }
  .link:hover:not(:disabled) {
    color: var(--color-text);
    background: var(--color-surface-hover);
  }
  .link:focus-visible {
    outline: 2px solid var(--color-border-brand);
    outline-offset: 2px;
  }

  /* ── 进度 ── */
  .progress {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .bar {
    position: relative;
    height: 4px;
    border-radius: var(--radius-pill);
    background: var(--color-surface-active);
    overflow: hidden;
  }
  .bar > i {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--color-brand);
    transition: width var(--duration-slow) var(--ease);
  }
  .bar[data-indeterminate='true'] > i {
    width: 32% !important;
    animation: sway 1.4s var(--ease) infinite;
  }
  .progress[data-stage='verifying'] .bar > i {
    background: var(--color-success);
  }
  @keyframes sway {
    0% { transform: translateX(-60%); }
    100% { transform: translateX(320%); }
  }

  /* ── 操作 ── */
  .actions {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex-wrap: wrap;
  }
  .actions .primary {
    min-height: 34px;
    padding: 0 var(--space-4);
    font-size: var(--text-base);
  }

  .confirm {
    padding: var(--space-3) var(--space-4);
    border: 1px solid var(--color-border-strong);
    border-radius: var(--radius-control);
    background: var(--color-surface);
  }
  .confirm p {
    margin-bottom: var(--space-3);
    font-size: var(--text-sm);
    line-height: var(--leading-normal);
    color: var(--color-text-secondary);
  }

  .note {
    font-size: var(--text-sm);
    line-height: var(--leading-normal);
    color: var(--color-text-secondary);
  }
  .note[data-tone='warn'] { color: var(--color-warning); }
  .note[data-tone='bad'] { color: var(--color-danger); }
  .note[data-tone='ok'] { color: var(--color-success); }

  /* ── 技术细节默认收起：想核对的人再展开 ── */
  .tech {
    border-top: 1px solid var(--color-border);
    padding-top: var(--space-3);
  }
  .tech summary {
    cursor: pointer;
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    list-style: none;
    min-height: 28px;
    display: flex;
    align-items: center;
    gap: var(--space-1);
  }
  .tech summary::-webkit-details-marker { display: none; }
  .tech summary::before {
    content: '›';
    display: inline-block;
    transition: transform var(--duration) var(--ease);
  }
  .tech[open] summary::before { transform: rotate(90deg); }
  .tech summary:hover { color: var(--color-text-secondary); }
  .tech summary:focus-visible {
    outline: 2px solid var(--color-border-brand);
    outline-offset: 2px;
    border-radius: var(--radius-control);
  }
  .tech-body {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding-top: var(--space-2);
    font-size: var(--text-xs);
    line-height: var(--leading-loose);
    color: var(--color-text-muted);
  }

  @media (prefers-reduced-motion: reduce) {
    .bar[data-indeterminate='true'] > i { animation: none; transform: none; }
    .bar > i { transition: none; }
    .tech summary::before { transition: none; }
  }
</style>
