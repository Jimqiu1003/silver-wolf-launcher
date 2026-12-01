<script lang="ts">
  import { EMPTY_IMAGE, loadArtwork } from '../lib/artwork'
  import { pickField } from '../lib/view'
  import type { ArtworkImage, ArtworkView, Field, GameEntry, InstallView } from '../lib/view'
  import Artwork from '../components/Artwork.svelte'
  import StateBlock from '../components/StateBlock.svelte'

  // 游戏库（P3）。
  //
  // 这一页只消费 api.games() 的只读视图（数据由 App 取一次后传进来，
  // 不在页面里再取一遍——两份数据源会在切换瞬间不一致，GameSwitcher 同理）。
  //
  // 增删游戏不在 P3：`Games()` 目前只读，多游戏注册要等 U1 扩展。
  // 所以"添加游戏"这个按钮存在但明确标注未实现，而不是藏起来——
  // 藏起来用户会以为"是不是我找不到入口"，标注了才知道"该等下一个版本"。

  export let games: GameEntry[] | null = null
  export let loading = false
  /** games 为 null 时的原因（后端原文）。 */
  export let message = ''
  export let activeGameId: string | null = null
  export let onSelect: (id: string) => void = () => {}

  type Filter = 'all' | 'installed' | 'missing'

  type Row = {
    id: string
    name: string
    installed: boolean
    versionLabel: string
    versionNote: string
    caps: { key: string; label: string }[]
    card: Field<ArtworkImage>
  }

  const FILTERS: { id: Filter; label: string }[] = [
    { id: 'all', label: '全部' },
    { id: 'installed', label: '已安装' },
    { id: 'missing', label: '未安装' },
  ]

  // 能力标识 → 中文。缺失的键回落原标识，不隐藏（未知能力也该显示出来）
  const CAP_LABELS: Record<string, string> = {
    'private-server': '私服',
    'mod-injection': 'MOD',
    profile: '配置档',
    'network-hook': '网络注入',
    'external-server': '外部服务端',
  }

  let query = ''
  let filter: Filter = 'all'
  let addOpen = false
  let artworkByGame: Record<string, ArtworkView> = {}

  // ── 素材：每个游戏一张卡图 ──────────────────────────────
  // 后端未就绪时 loadArtwork 返回 unavailable，卡片显示占位块而非裂图。
  let requested = new Set<string>()

  async function loadMissing(list: GameEntry[]) {
    const todo = list.filter((g) => !requested.has(g.id))
    if (!todo.length) return
    todo.forEach((g) => requested.add(g.id))
    const loaded = await Promise.all(todo.map(async (g) => [g.id, await loadArtwork(g.id)] as const))
    const next: Record<string, ArtworkView> = { ...artworkByGame }
    for (const [id, view] of loaded) next[id] = view
    artworkByGame = next
  }

  $: if (games) void loadMissing(games)

  // ── 行数据 ────────────────────────────────────────────
  // 注意：artworkByGame / query / filter 都必须**显式**出现在 `$:` 语句里。
  // Svelte 4 的依赖分析不进函数体，写成 `$: rows = games.map(toRow)` 时
  // 素材到达后卡片不会重算（这里踩过一次）。
  function toRow(g: GameEntry, art: Record<string, ArtworkView>): Row {
    const installsField = pickField<InstallView[]>(g.installs, [])
    const installs = installsField.state === 'ok' ? installsField.value : []
    const primary = installs[0] ?? null
    const versionField = primary ? pickField<string>(primary.version, '') : null

    const view = art[g.id]
    // 版本未知时给明确文案，不给空字符串（P3 验收 F3）
    const version = versionField?.state === 'ok' && versionField.value ? versionField.value : ''
    return {
      id: g.id,
      name: g.name,
      installed: installs.some((i) => i.valid !== false),
      versionLabel: version ? `版本 ${version}` : '版本未知',
      versionNote: versionField?.state === 'ok' ? '' : (versionField?.message ?? ''),
      caps: (g.capabilities ?? []).map((key) => ({ key, label: CAP_LABELS[key] ?? key })),
      card: view ? view.Card : { state: 'unknown', value: EMPTY_IMAGE, message: '正在读取素材' },
    }
  }

  function match(row: Row, q: string, f: Filter): boolean {
    const needle = q.trim().toLowerCase()
    if (needle && !row.name.toLowerCase().includes(needle) && !row.id.toLowerCase().includes(needle)) {
      return false
    }
    if (f === 'installed') return row.installed
    if (f === 'missing') return !row.installed
    return true
  }

  $: rows = (games ?? []).map((g) => toRow(g, artworkByGame))
  $: shown = rows.filter((row) => match(row, query, filter))
  $: installedCount = rows.filter((r) => r.installed).length
</script>

<header class="head">
  <div>
    <h1>游戏库</h1>
    <p class="muted sub">切换游戏不会中断正在运行的任务，每个游戏各自记住上次停留的页面。</p>
  </div>
  <button class="quiet" on:click={() => (addOpen = !addOpen)} aria-expanded={addOpen}>
    添加游戏
  </button>
</header>

{#if addOpen}
  <StateBlock
    state="not-implemented"
    title="多游戏注册尚未实现"
    message="当前 api.games() 只提供只读列表，新增游戏需要注册表写入能力（U1 扩展），将在后续阶段实现。"
  />
{/if}

<div class="toolbar">
  <input
    type="text"
    class="search mono"
    placeholder="按名称搜索"
    aria-label="搜索游戏"
    bind:value={query}
  />

  <div class="filters" role="group" aria-label="安装状态筛选">
    {#each FILTERS as f (f.id)}
      <button
        class="chip"
        class:active={filter === f.id}
        aria-pressed={filter === f.id}
        on:click={() => (filter = f.id)}
      >
        {f.label}
      </button>
    {/each}
  </div>

  {#if games && games.length}
    <p class="count dim">{shown.length} / {rows.length} 个游戏 · 已安装 {installedCount}</p>
  {/if}
</div>

{#if loading}
  <StateBlock state="loading" title="正在读取游戏列表" />
{:else if games === null}
  <StateBlock state="unknown" title="读不到游戏列表" message={message} />
{:else if games.length === 0}
  <StateBlock
    state="not-implemented"
    title="还没有添加游戏"
    message="添加游戏将在后续阶段实现（多游戏注册需要扩展注册表写入）。现在可先在「设置」里指定客户端目录。"
    actionLabel="添加游戏"
    onAction={() => (addOpen = true)}
  />
{:else if shown.length === 0}
  <StateBlock
    state="empty"
    title="没有匹配的游戏"
    message={`当前筛选：${FILTERS.find((f) => f.id === filter)?.label}${query.trim() ? `，关键词「${query.trim()}」` : ''}`}
    actionLabel="清除筛选"
    onAction={() => {
      query = ''
      filter = 'all'
    }}
  />
{:else}
  <div class="grid">
    {#each shown as row (row.id)}
      <button
        class="card"
        class:current={row.id === activeGameId}
        aria-current={row.id === activeGameId ? 'true' : undefined}
        on:click={() => onSelect(row.id)}
      >
        <div class="card-art">
          <Artwork field={row.card} name={row.name} kind="card" gameId={row.id} />
        </div>

        <div class="card-body">
          <div class="card-top">
            <span class="card-name">{row.name}</span>
            <span class="tag" data-tone={row.installed ? 'ok' : 'warn'}>
              {row.installed ? '已安装' : '未安装'}
            </span>
          </div>

          <div class="card-meta">
            <span class="mono">{row.versionLabel}</span>
            {#if row.versionNote}<span class="dim note">{row.versionNote}</span>{/if}
          </div>

          {#if row.caps.length}
            <div class="caps">
              {#each row.caps as cap (cap.key)}
                <span class="tag cap">{cap.label}</span>
              {/each}
            </div>
          {:else}
            <div class="dim note">该游戏未声明任何可插拔能力</div>
          {/if}
        </div>
      </button>
    {/each}
  </div>
{/if}

<style>
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--space-6);
  }
  h1 {
    font-size: var(--text-2xl);
    font-weight: var(--weight-semibold);
    letter-spacing: 0.01em;
  }
  .sub { margin-top: var(--space-1); font-size: var(--text-base); }
  .head button { flex: none; }

  /* ── 工具栏 ───────────────────────────────────────────── */
  .toolbar {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-3);
  }
  .search { flex: 0 1 280px; }

  .filters { display: flex; gap: var(--space-1); }

  /* 筛选片：选中态靠底色与文字色，不靠 glow */
  .chip {
    padding: 5px 12px;
    border-radius: var(--radius-pill);
    background: transparent;
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
  }
  .chip.active {
    background: var(--color-brand-soft);
    border-color: var(--color-border-brand);
    color: var(--color-text);
  }

  .count { margin-left: auto; font-size: var(--text-xs); }

  /* ── 卡片网格 ─────────────────────────────────────────── */
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
    gap: var(--layout-card-gap);
  }

  /* 整张卡是一个按钮：键盘可直达，不需要在卡里再塞焦点目标 */
  .card {
    display: flex;
    flex-direction: column;
    gap: 0;
    padding: 0;
    overflow: hidden;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-card);
    background: var(--color-base-bg);
    text-align: left;
  }
  .card:hover:not(.current) {
    border-color: var(--color-border-strong);
    background: var(--color-base-bg);
  }
  /* 当前游戏：边框用品牌色，不加阴影、不加位移 */
  .card.current {
    border-color: var(--color-border-brand);
  }

  .card-art {
    display: block;
    border-bottom: 1px solid var(--color-border);
  }

  .card-body {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-4);
  }

  .card-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
  }
  .card-name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-md);
    font-weight: var(--weight-medium);
    color: var(--color-text);
  }

  .card-meta {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
  }
  .note { font-size: var(--text-xs); }

  .caps { display: flex; flex-wrap: wrap; gap: var(--space-1); }
  .cap { height: 20px; font-size: var(--text-xs); }

  @media (prefers-reduced-motion: reduce) {
    .card, .chip { transition: none; }
  }
</style>
