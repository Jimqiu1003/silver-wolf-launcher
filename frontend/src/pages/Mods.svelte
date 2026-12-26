<script lang="ts">
  import { onMount } from 'svelte'
  export let gameId = ''
  import { api, errText } from '../lib/api'
  import { modCountDisabled, parseMods } from '../lib/mods'
  import type { ModView, ModsData, ModsView } from '../lib/view'
  import { fromFieldState } from '../components/state-block'
  import StateBlock from '../components/StateBlock.svelte'

  // MOD 管理（P4）。
  //
  // 这一页做三件事：把 MOD 目录的真实情况读出来并按四态呈现、让用户启停、
  // 把冲突摆在最显眼的位置。三件事都有同一个前提——**不说谎**：
  //
  //   · 未配置 SRMI 目录时后端给 unavailable，页面说的是"未配置"，
  //     不是"你还没有 MOD"（这两件事用户要做的事完全不同）；
  //   · 开关是后端状态的回声，不是本地状态：点击后不乐观更新，
  //     成功重读列表，失败什么都不改（于是"回滚"这件事自然成立）；
  //   · conflicts 非空必须显示警告条，不能让用户自己发现。
  //
  // 「禁用」= 目录名加 DISABLED 前缀（d3dx.ini 里 exclude_recursive = DISABLED*），
  // 后端只改目录名，页面不碰文件。

  /** 外层不可用时的占位：页面只在 block === 'ready' 时读它。 */
  const EMPTY: ModsData = { items: [], conflicts: [] }

  let view: ModsView = { state: 'unknown', value: EMPTY, message: '' }
  /** 只有首次读取用整页加载态；重读不闪，避免列表在操作后整体消失。 */
  let loading = true
  /** 正在切换的 relPath；非空即视为"有一次操作在飞"，所有开关暂时不可点。 */
  let pending = ''
  let actionError = ''
  let actionMsg = ''

  // ── 派生 ────────────────────────────────────────────────
  $: data = view.state === 'ok' ? view.value : EMPTY
  $: disabledCount = modCountDisabled(data)
  // 已启用数不另写函数：总数减已禁用，语义只有一处出处
  $: enabledCount = data.items.length - disabledCount
  // 后端四态 → 界面六态：ready 表示"读到了且有内容"，empty 表示"读到了但为空"
  $: block = fromFieldState(view.state, data.items.length === 0)
  $: busy = pending !== ''

  /** 展示名：后端给的名字优先，其次磁盘目录名，最后是相对路径。 */
  function title(m: ModView): string {
    return m.name.trim() || m.dirName.trim() || m.relPath
  }

  // 冲突类型 → 中文。未登记的类型回落原标识，隐藏会让新类型悄悄失去警告。
  const CONFLICT_LABELS: Record<string, string> = {
    'duplicate-name': '重复名称',
    'case-collision': '仅大小写不同',
    'reserved-name': '保留名',
  }

  // ── 数据加载 ───────────────────────────────────────────
  async function load(showSpinner = false) {
    if (showSpinner) loading = true
    try {
      view = parseMods(await (gameId ? api.labMods(gameId) : api.mods()))
    } catch (e) {
      // 绑定缺失/调用抛错也是"读不到"，绝不能落成"没有 MOD"
      view = { state: 'error', value: EMPTY, message: errText(e) }
    } finally {
      loading = false
    }
  }

  onMount(() => {
    void load(true)
  })

  // ── 启停 ───────────────────────────────────────────────
  async function toggle(m: ModView) {
    // 连点保护：一次只放一个操作过去；canToggle 为 false 的行永远不动
    if (busy || !m.canToggle) return

    pending = m.relPath
    actionError = ''
    actionMsg = ''

    try {
      const msg = await (gameId ? api.toggleLabMod(gameId, m.relPath, !m.enabled) : api.toggleMod(m.relPath, !m.enabled))
      actionMsg = msg || ''
      // 改名会改 relPath、也可能改变冲突集合，乐观更新只能猜对一半，
      // 所以成功后一律重读后端（重读失败会落到 error 态，也不会假装成功）
      await load()
    } catch (e) {
      // 没有乐观更新，因此这里不需要"回滚"：开关显示的始终是后端状态
      actionError = errText(e)
    } finally {
      pending = ''
    }
  }
</script>

<header class="head">
  <div class="titles">
    <h1>MOD 管理</h1>
    <p class="muted sub">
      启停由目录名前缀决定：禁用时加 <span class="mono">DISABLED</span> 前缀，
      <span class="mono">d3dx.ini</span> 的 <span class="mono">exclude_recursive = DISABLED*</span>
      会让加载器跳过它。不移动、不删除任何文件。
    </p>
  </div>

  {#if view.state === 'ok'}
    <div class="stats" role="group" aria-label="MOD 统计">
      <span class="stat">总数 <b class="mono">{data.items.length}</b></span>
      <span class="stat">已启用 <b class="mono">{enabledCount}</b></span>
      <span class="stat">已禁用 <b class="mono">{disabledCount}</b></span>
    </div>
  {/if}
</header>

{#if view.state === 'ok' && data.conflicts.length}
  <section class="conflicts" aria-label="MOD 冲突">
    <p class="conflicts-head">
      检测到 {data.conflicts.length} 处冲突，同时启用时加载结果不确定，请先处理
    </p>
    <ul>
      {#each data.conflicts as c, i (i)}
        <li class="conflict">
          <span class="tag" data-tone="warn">{CONFLICT_LABELS[c.kind] ?? c.kind}</span>
          {#if c.names.length}
            <span class="mono names">{c.names.join('、')}</span>
          {/if}
          {#if c.reason}<p class="conflict-reason">{c.reason}</p>{/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

{#if actionError}
  <div class="banner" data-tone="bad" role="alert">{actionError}</div>
{:else if actionMsg}
  <div class="banner" data-tone="ok">{actionMsg}</div>
{/if}

{#if loading}
  <StateBlock state="loading" title="正在读取 MOD 列表" />
{:else if block === 'ready'}
  <ul class="mods">
    {#each data.items as m (m.relPath)}
      <li class="mod">
        <div class="mod-main">
          <div class="mod-id">
            <span class="mod-name">{title(m)}</span>
            {#if m.dirName && m.dirName !== title(m)}
              <span class="mono dir" title={m.relPath}>{m.dirName}</span>
            {/if}
          </div>

          <div class="mod-state">
            <span class="tag" data-tone={m.enabled ? 'ok' : undefined}>
              {m.enabled ? '已启用' : '已禁用'}
            </span>

            <!-- 用 button + role="switch" 而不是 checkbox：
                 受控 checkbox 被点击后浏览器会自己改 checked，后端失败时
                 界面就得手动回滚 DOM；button 的视觉完全由数据决定。 -->
            <button
              class="switch"
              role="switch"
              aria-checked={m.enabled}
              aria-label={`切换 ${title(m)}`}
              data-on={m.enabled}
              disabled={!m.canToggle || busy}
              on:click={() => toggle(m)}
            >
              <span class="knob" aria-hidden="true"></span>
              <span class="switch-text">
                {pending === m.relPath
                  ? '切换中…'
                  : !m.canToggle
                    ? '不可切换'
                    : m.enabled
                      ? '点击禁用'
                      : '点击启用'}
              </span>
            </button>
          </div>
        </div>

        {#if !m.canToggle}
          <!-- 点不动的开关必须说明原因，否则用户会以为界面坏了 -->
          <p class="reason">{m.reason || '该 MOD 不支持在界面中切换'}</p>
        {/if}
      </li>
    {/each}
  </ul>
{:else if block === 'empty'}
  <StateBlock
    state="empty"
    title="还没有 MOD"
    message="MOD 目录已找到，但里面没有子目录。把 MOD 放进去后重新读取。"
    actionLabel="重新读取"
    onAction={() => void load(true)}
  />
{:else if block === 'unavailable'}
  <StateBlock
    state="unavailable"
    title={gameId ? '未配置当前游戏的 MOD 目录' : '未配置 SRMI MOD 目录'}
    message={view.message ||
      'MOD 目录由 XXMI 配置决定。请先在 XXMI 中配置 SRMI importer，再回到本页。'}
    actionLabel="重新读取"
    onAction={() => void load(true)}
  />
{:else if block === 'error'}
  <StateBlock
    state="error"
    title="读取 MOD 列表失败"
    message={view.message ?? ''}
    actionLabel="重试"
    onAction={() => void load(true)}
  />
{:else}
  <StateBlock
    state="unknown"
    title="MOD 状态未知"
    message={view.message || '后端没有给出可用的 MOD 视图，先不要按这里的结论操作。'}
    actionLabel="重新读取"
    onAction={() => void load(true)}
  />
{/if}

<style>
  /* 区块之间的间距由外壳的 .content 用 gap 承担，页面自己不再写 margin */
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--space-6);
  }
  .titles { min-width: 0; }
  h1 {
    font-size: var(--text-2xl);
    font-weight: var(--weight-semibold);
    letter-spacing: 0.01em;
  }
  .sub {
    margin-top: var(--space-1);
    max-width: 68ch;
    font-size: var(--text-sm);
    line-height: var(--leading-normal);
  }

  /* ── 汇总 ─────────────────────────────────────────────── */
  .stats {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-4);
    flex: none;
    padding-top: var(--space-2);
    font-size: var(--text-sm);
    color: var(--color-text-muted);
  }
  .stat b {
    margin-left: var(--space-1);
    color: var(--color-text);
    font-weight: var(--weight-medium);
  }

  /* ── 冲突 ─────────────────────────────────────────────── */
  /* 警告条用语义色边框与底纹，不加阴影、不加发光：
     它要的是"被读到"，不是"抢走整页注意力"。 */
  .conflicts {
    padding: var(--space-4);
    border: 1px solid var(--color-warning-border);
    border-radius: var(--radius-card);
    background: var(--color-warning-soft);
  }
  .conflicts-head {
    font-size: var(--text-base);
    font-weight: var(--weight-medium);
    color: var(--color-warning);
  }
  .conflicts ul {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    margin: var(--space-3) 0 0;
    padding: 0;
    list-style: none;
  }
  .conflict {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
  }
  .conflict .tag { height: 20px; font-size: var(--text-xs); }
  .names { font-size: var(--text-sm); color: var(--color-text-secondary); }
  .conflict-reason {
    flex: 1 1 100%;
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
    line-height: var(--leading-normal);
  }

  /* ── 操作反馈 ─────────────────────────────────────────── */
  .banner {
    padding: var(--space-3) var(--space-4);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-card);
    background: var(--color-base-bg);
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
    white-space: pre-wrap;
    word-break: break-word;
  }
  .banner[data-tone='bad'] {
    border-color: var(--color-danger-border);
    background: var(--color-danger-soft);
    color: var(--color-danger);
  }

  /* ── MOD 列表 ─────────────────────────────────────────── */
  /* 行式清单而非卡片墙：一屏能看到更多条目，操作列也自然对齐 */
  .mods {
    margin: 0;
    padding: 0;
    list-style: none;
    border-top: 1px solid var(--color-border);
  }
  .mod {
    padding: var(--space-3) 0;
    border-bottom: 1px solid var(--color-border);
  }

  .mod-main {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
  }

  .mod-id {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-3);
    min-width: 0;
  }
  .mod-name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-md);
    color: var(--color-text);
  }
  .dir {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-xs);
    color: var(--color-text-muted);
  }

  .mod-state { display: flex; align-items: center; gap: var(--space-2); flex: none; }

  .reason {
    margin-top: var(--space-2);
    font-size: var(--text-sm);
    color: var(--color-warning);
  }

  /* ── 开关 ─────────────────────────────────────────────── */
  /* 状态不只靠颜色：轨道里的滑块位置 + 行内「已启用 / 已禁用」文字
     + 开关自身文案三者同时表达，色盲用户也能分辨。 */
  .switch {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    padding: 4px 10px 4px 6px;
    border-radius: var(--radius-pill);
    background: var(--color-surface);
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
  }
  .switch-text { white-space: nowrap; }

  .knob {
    position: relative;
    width: 26px;
    height: 14px;
    flex: none;
    border-radius: var(--radius-pill);
    background: var(--color-elevated);
    transition: background var(--duration) var(--ease);
  }
  .knob::after {
    content: '';
    position: absolute;
    top: 2px;
    left: 2px;
    width: 10px;
    height: 10px;
    border-radius: var(--radius-pill);
    background: var(--color-text-muted);
    transition:
      transform var(--duration) var(--ease),
      background var(--duration) var(--ease);
  }
  .switch[data-on='true'] .knob { background: var(--color-brand-soft); }
  .switch[data-on='true'] .knob::after {
    transform: translateX(12px);
    background: var(--color-brand);
  }
  .switch[data-on='true'] .switch-text { color: var(--color-text); }

  @media (prefers-reduced-motion: reduce) {
    .knob,
    .knob::after { transition: none; }
  }

  /* 窄屏：名称与操作分两行，操作列靠左跟上名称 */
  @media (max-width: 760px) {
    .head { flex-direction: column; gap: var(--space-3); }
    .mod-main { flex-wrap: wrap; }
  }
</style>
