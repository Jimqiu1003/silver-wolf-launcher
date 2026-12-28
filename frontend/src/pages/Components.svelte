<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText } from '../lib/api'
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

<h2 class="visually-hidden">组件</h2>
<header class="page-tools">
  <slot/>
  <p class="page-description">从本机读取组件。点击检查后才会联网查询新版。</p>
  <div class="actions">
    <button class="quiet" on:click={checkComponents} disabled={checkingComps} aria-busy={checkingComps}>
      {checkingComps ? '检查中…' : '检查组件更新'}
    </button>
  </div>
</header>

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


<style>
  .actions { display: flex; gap: var(--space-2); flex: none; }
  .actions button { min-height: var(--toolbar-height); font-size: var(--text-control); }

  .count {
    margin-left: 8px;
    font-size: var(--text-sm);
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
    grid-template-columns: minmax(0,1.7fr) repeat(2,minmax(0,1fr)) minmax(0,0.85fr) minmax(0,2fr);
    gap: var(--space-3);
    align-items: center;
    padding: 12px var(--layout-panel-pad);
    border-bottom: 1px solid var(--color-border);
  }
  .row:last-child { border-bottom: none; }

  .cell { display: flex; flex-direction: column; gap: 3px; min-width: 0; font-size: var(--text-control); overflow-wrap: anywhere; }
  .label {
    font-size: var(--text-sm);
    color: var(--color-text-muted);
    text-transform: none;
  }
  .name { gap: 4px; }
  .comp { color: var(--color-text); }
  .note { font-size: var(--text-sm); color: var(--color-text-muted); line-height: 1.5; }
  .msg { color: var(--color-warning); }

  .badge {
    align-self: flex-start;
    padding: 1px 8px;
    border-radius: var(--radius-pill);
    border: 1px solid var(--color-border-strong);
    font-size: var(--text-sm);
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
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
    background: none;
    border: none;
    padding: 0;
    cursor: pointer;
  }
  .path:hover { color: var(--color-text); }
  .path[aria-expanded='true'] { white-space: normal; word-break: break-all; }

  .foot { font-size: var(--text-sm); color: var(--color-text-muted); }

  @container workspace (max-width: 750px) {
    .page-tools { justify-content: space-between; }
    .page-description { flex-basis: 100%; order: 3; }
    .row { gap: var(--space-2); }
  }
</style>
