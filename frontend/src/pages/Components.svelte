<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText } from '../lib/api'
  import { deriveUpdateView } from '../lib/update'
  import type { State } from '../lib/types'
  import type { ComponentEntry, Field } from '../lib/view'
  import {
    groupComponents,
    parseComponents,
    statusLabel,
    statusTone,
  } from './components-data'
  import StateBlock from '../components/StateBlock.svelte'

  // 组件页（P4 重建）。
  //
  // 两条路径分工，这是本页最重要的一条纪律：
  //   首屏 api.components()   —— 只读本地配置与已安装状态，不联网，几十毫秒；
  //   点击「检查组件更新」    —— 走 GitHub 查上游最新发布，带 25 秒超时。
  // 把慢操作放在首屏意味着每次进页面都可能卡 25 秒，所以挂载时**只**读快路径。
  //
  // 四态纪律（见 lib/view.ts / components/state-block.ts）：
  // 必须按 field.state 分支渲染；unavailable 不能渲染成空列表；
  // 绝不把「读不到」渲染成「没有」。

  /** 来自 App 的快照（更新状态与运行态都从这里取）。 */
  export let state: State

  let compView: Field<ComponentEntry[]> = {
    state: 'unknown',
    value: [],
    message: '正在读取组件…',
  }
  let loaded = false
  let expanded = new Set<string>()

  /** 读快路径。失败也落在四态里，不吞掉。 */
  async function load() {
    try {
      compView = parseComponents(await api.components())
    } catch (e) {
      compView = { state: 'error', value: [], message: errText(e) }
    } finally {
      loaded = true
    }
  }

  onMount(load)

  $: groups = compView.state === 'ok' ? groupComponents(compView.value) : []

  function togglePath(id: string) {
    const next = new Set(expanded)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    expanded = next
  }

  // ── 本程序自更新 ──────────────────────────────────────
  let checking = false
  let checkMsg = ''

  async function checkUpdate() {
    if (checking) return
    checking = true
    checkMsg = '正在查询上游…'
    try {
      const st = await api.checkUpdate()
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
    sessionActive: !!state.running?.session,
    sessionUnknown: state.running?.sessionPhase === 'unknown',
    busy: !!busy,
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

  // ── 外部组件更新检查（慢，只在点击时调）──────────────────
  let checkingComps = false
  let compMsg = ''

  async function checkComponents() {
    if (checkingComps) return
    checkingComps = true
    compMsg = '正在查询上游最新发布…（最多 25 秒）'
    try {
      const rows = await api.checkComponents()
      compMsg = `已检查 ${rows?.length ?? 0} 个组件的上游发布`
      // 检查结果进了后端缓存，重读快路径即可显示，不再发请求
      await load()
    } catch (e) {
      compMsg = `组件检查失败：${errText(e)}`
    } finally {
      checkingComps = false
    }
  }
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
    <button class="quiet" on:click={checkComponents} disabled={checkingComps} aria-busy={checkingComps}>
      {checkingComps ? '检查中…' : '检查组件更新'}
    </button>
  </div>
</header>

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

{#if !loaded}
  <StateBlock state="loading" title="正在读取组件状态" />
{:else if compView.state === 'unavailable'}
  <!-- 不可用 ≠ 空列表：必须说明"去哪儿配"，并给一个重试入口 -->
  <StateBlock
    state="unavailable"
    title="组件信息当前不可用"
    message={compView.message}
    actionLabel="重新读取"
    onAction={load}
  />
{:else if compView.state === 'error'}
  <StateBlock
    state="error"
    title="读取组件状态失败"
    message={compView.message}
    actionLabel="重试"
    onAction={load}
  />
{:else if compView.state === 'unknown'}
  <StateBlock state="unknown" title="组件状态未初始化" message={compView.message} />
{:else if groups.length === 0}
  <StateBlock state="empty" title="没有任何组件" message="登记表是空的；这不正常，请报告该问题。" />
{:else}
  {#each groups as group (group.kind)}
    <section class="panel group">
      <div class="panel-title" data-group={group.kind}>
        {group.label}
        <span class="count">{group.items.length} 项</span>
      </div>
      <div class="rows">
        <div class="row head-row" aria-hidden="true">
          <span class="label">组件</span>
          <span class="label">本地版本</span>
          <span class="label">上游最新</span>
          <span class="label">状态</span>
          <span class="label">路径</span>
        </div>
        {#each group.items as c (c.id)}
          <article class="row">
            <div class="cell name">
              <span class="comp">{c.name}</span>
              {#if c.note}<span class="note">{c.note}</span>{/if}
            </div>

            <div class="cell">
              <span class="mono">{c.localVersion || '未读到'}</span>
            </div>

            <div class="cell">
              {#if c.latestVersion}
                {#if c.latestUrl}
                  <a class="mono" href={c.latestUrl} target="_blank" rel="noreferrer">{c.latestVersion}</a>
                {:else}
                  <span class="mono">{c.latestVersion}</span>
                {/if}
              {:else}
                <!-- 没查过上游是正常状态，不是"未知错误" -->
                <span class="dim">未检查</span>
              {/if}
            </div>

            <div class="cell">
              <span class="badge" data-tone={statusTone(c.status)}>{statusLabel(c.status)}</span>
              {#if c.message}<span class="note msg">{c.message}</span>{/if}
            </div>

            <div class="cell">
              {#if c.localPath}
                <button
                  class="path mono"
                  title={c.localPath}
                  aria-expanded={expanded.has(c.id)}
                  on:click={() => togglePath(c.id)}
                >
                  {c.localPath}
                </button>
              {:else}
                <span class="dim">未配置路径</span>
              {/if}
            </div>
          </article>
        {/each}
      </div>
    </section>
  {/each}
{/if}

{#if compMsg}
  <p class="foot" data-role="components-check-msg">{compMsg}</p>
{/if}

<p class="foot">
  上游最新版本的比对是「检查组件更新」这个动作的结果；进页面时只读本地状态，不联网。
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

  .count {
    margin-left: 8px;
    font-size: 11.5px;
    font-weight: 400;
    color: var(--color-text-muted);
  }

  .rows { display: flex; flex-direction: column; }
  .head-row {
    padding-top: 10px;
    padding-bottom: 8px;
    border-bottom: 1px solid var(--color-border);
  }
  .row {
    display: grid;
    grid-template-columns: minmax(180px, 1.2fr) auto auto auto minmax(160px, 1fr);
    gap: 16px;
    align-items: start;
    padding: 12px 16px;
    border-bottom: 1px solid var(--color-border);
  }
  .row:last-child { border-bottom: none; }

  .cell { display: flex; flex-direction: column; gap: 3px; min-width: 0; font-size: 13px; }
  .label {
    font-size: 11px;
    color: var(--color-text-muted);
    text-transform: none;
  }
  .name { gap: 4px; }
  .comp { color: var(--color-text); }
  .note { font-size: 11.5px; color: var(--color-text-muted); line-height: 1.5; }
  .msg { color: var(--color-warning); }

  .badge {
    align-self: flex-start;
    padding: 1px 8px;
    border-radius: var(--radius-pill);
    border: 1px solid var(--color-border-strong);
    font-size: 11.5px;
    color: var(--color-text-secondary);
  }
  .badge[data-tone='ok'] {
    border-color: var(--color-success-border);
    background: var(--color-success-soft);
    color: var(--color-success);
  }
  .badge[data-tone='warn'] {
    border-color: var(--color-warning-border);
    background: var(--color-warning-soft);
    color: var(--color-warning);
  }
  .badge[data-tone='bad'] {
    border-color: var(--color-danger-border);
    background: var(--color-danger-soft);
    color: var(--color-danger);
  }

  /* 长路径截断，点一下看全文：窗口宽度不可能容纳 D:\… 的完整路径 */
  .path {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-align: left;
    font-size: 11.5px;
    color: var(--color-text-secondary);
    background: none;
    border: none;
    padding: 0;
    cursor: pointer;
  }
  .path:hover { color: var(--color-text); }
  .path[aria-expanded='true'] { white-space: normal; word-break: break-all; }

  .foot { margin-top: 16px; font-size: 12px; color: var(--color-text-muted); }

  .update-bar {
    display: flex;
    align-items: center;
    gap: 10px;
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
