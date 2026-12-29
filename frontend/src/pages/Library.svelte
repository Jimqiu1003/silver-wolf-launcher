<script lang="ts">
  import { galleryFor, coverField, getChoice } from '../lib/posters'
  import { EMPTY_IMAGE } from '../lib/artwork'
  import { pickField } from '../lib/view'
  import type { ArtworkImage, ArtworkView, Field, GameEntry, InstallView } from '../lib/view'
  import Artwork from '../components/Artwork.svelte'
  import StateBlock from '../components/StateBlock.svelte'

  // 游戏库（P3）。
  //
  // 这一页只消费 api.games() 的只读视图（数据由 App 取一次后传进来，
  // 不在页面里再取一遍——两份数据源会在切换瞬间不一致，GameSwitcher 同理）。
  //
  export let onRefresh: () => Promise<void> = async () => {}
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
    unknown: boolean
    installed: boolean
    incomplete: boolean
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
    'game-settings': '游戏设置',
    'private-server': '私服',
    'mod-injection': 'MOD',
    profile: '配置档',
    'network-hook': '网络注入',
    'external-server': '外部服务端',
    'players': '账号与背包',
  }

  let query = ''
  let filter: Filter = 'all'
  let artworkByGame: Record<string, ArtworkView> = {}

  // ── 素材：每个游戏一张卡图 ──────────────────────────────
  // 后端未就绪时 loadArtwork 返回 unavailable，卡片显示占位块而非裂图。
  let focal: Record<string,number> = {}
  let requested = new Set<string>()

  async function loadMissing(list: GameEntry[]) {
    const todo = list.filter((g) => !requested.has(g.id))
    if (!todo.length) return
    todo.forEach((g) => requested.add(g.id))
    const loaded = await Promise.all(todo.map(async (g) => {
      const gallery = await galleryFor(g.id)
      focal[g.id] = getChoice(gallery, 'card').focus
      return [g.id, { ...gallery.original, Card:coverField(gallery, 'card') }] as const
    }))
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
    const primary = installs.find(i => i.valid) ?? null
    const versionField = primary ? pickField<string>(primary.version, '') : null

    const view = art[g.id]
    // 版本未知时给明确文案，不给空字符串（P3 验收 F3）
    const version = versionField?.state === 'ok' && versionField.value ? versionField.value : ''
    return {
      id: g.id,
      name: g.name,
      unknown: installsField.state === 'error' || installsField.state === 'unknown',
      installed: !!primary,
      incomplete: !!g.incomplete,
      versionLabel: g.referenceVersion ? '共享客户端 ' + g.referenceVersion : version ? `版本 ${version}` : '版本未知',
      versionNote: g.incomplete || g.referenceVersion ? '独立客户端尚未就绪' : versionField?.state === 'ok' ? '' : (versionField?.message ?? installsField.message ?? ''),
      caps: (g.capabilities ?? []).filter(key => key !== 'game-lab').map((key) => ({ key, label: CAP_LABELS[key] ?? key })),
      card: view ? view.Card : { state: 'unknown', value: EMPTY_IMAGE, message: '正在读取素材' },
    }
  }

  function match(row: Row, q: string, f: Filter): boolean {
    const needle = q.trim().toLowerCase()
    if (needle && !row.name.toLowerCase().includes(needle) && !row.id.toLowerCase().includes(needle)) {
      return false
    }
    if (f === 'installed') return row.installed
    if (f === 'missing') return !row.unknown && !row.installed
    return true
  }

  $: rows = (games ?? []).map((g) => toRow(g, artworkByGame))
  $: shown = rows.filter((row) => match(row, query, filter))
  $: installedCount = rows.filter((r) => r.installed).length
</script>

<div class="page-tools toolbar">
  <input
    type="text"
    class="search"
    placeholder="按名称搜索"
    aria-label="搜索游戏"
    bind:value={query}
  />

  <div class="segments" role="group" aria-label="安装状态筛选">
    {#each FILTERS as f (f.id)}
      <button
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
  <button class="quiet" on:click={onRefresh} disabled={loading}>重新检测</button>
</div>

{#if loading}
  <StateBlock state="loading" title="正在读取游戏列表" />
{:else if games === null}
  <StateBlock state="unknown" title="读不到游戏列表" message={message} />
{:else if games.length === 0}
  <StateBlock
    state="empty"
    title="没有可用游戏"
    message="当前版本未加载任何游戏适配器。请重新检测。"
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
        <div class="card-art" style:--focus={(focal[row.id] ?? 50) + '%'}>
          {#if row.id === activeGameId}<span class="now">当前游戏</span>{/if}
          <Artwork field={row.card} name={row.name} kind="card" gameId={row.id} />
        </div>

        <div class="card-body">
          <div class="card-top">
            <span class="card-name">{row.name}</span>
            <span class="tag" data-tone={row.installed ? 'ok' : 'warn'}>
              {row.unknown ? '无法确认' : row.installed ? '已安装' : row.incomplete ? '未完整安装' : '未安装'}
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
  .toolbar .search {
    flex: 1 1 170px;
    min-width: 140px;
    height: var(--toolbar-height);
  }
  .count { margin-left: auto; font-size: var(--text-control); }
  @container workspace (max-width: 760px) {
    .count { flex-basis: 100%; order: 3; }
  }

  .grid {display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:clamp(12px,1.4vw,26px);}
  .card {
    position:relative;display:flex;min-width:0;min-height:clamp(340px,54vh,670px);
    flex-direction:column;justify-content:flex-end;isolation:isolate;overflow:hidden;
    padding:0;border:1px solid var(--line);border-radius:var(--radius-card);background:var(--panel);text-align:left;
  }
  .card.current {border-color:var(--accent);}
  .card-art,.card-art::after {position:absolute;inset:0;z-index:-1;}
  .card-art::after {content:'';background:linear-gradient(0deg,var(--hero-shade) 10%,var(--hero-partial) 32%,transparent 65%);z-index:0;}
  .card-art :global(.art[data-kind="card"]) {height:100%;aspect-ratio:auto;}
  .card-art :global(img) {object-position:var(--focus) center;transition:transform .36s var(--ease);}
  .card:hover,.card:focus-visible {border-color:var(--color-brand-hover);}
  .card:hover :global(img),.card:focus-visible :global(img) {transform:scale(1.038);}
  .now {position:absolute;z-index:1;top:14px;left:14px;padding:5px 10px;font-size:var(--text-sm);
    background:var(--hero-controls);backdrop-filter:blur(12px);border-radius:var(--radius-control);}
  .card-body {display:flex;min-width:0;width:100%;flex-direction:column;gap:8px;padding:clamp(14px,1.5vw,24px);}
  .card-top,.card-meta,.caps {display:flex;align-items:center;gap:8px;flex-wrap:wrap;}
  .card-name {font-size:clamp(19px,1.55vw,28px);font-weight:600;line-height:1.25;letter-spacing:.02em;}
  .card-meta {min-height:calc(3.2em + 4px);row-gap:4px;line-height:1.6;align-content:start;}
  .card-meta,.note {font-size:var(--text-sm);color:var(--hero-text);overflow-wrap:anywhere;}
  .card-top .tag {position:absolute;top:16px;right:12px;border:0;background:var(--hero-shade);}
  .caps {min-height:calc(3.2em + 4px);font-size:var(--text-sm);line-height:1.6;align-content:start;gap:4px 9px;margin-top:4px;}
  .caps .cap {color:var(--hero-text);padding:0;height:auto;border:none;font-size:var(--text-sm);}
  @container workspace (max-width:900px) {
    .grid {grid-template-columns:repeat(2,minmax(0,1fr));}
    .card {min-height:clamp(196px,33vh,350px);}
    .card-art::after {background:linear-gradient(0deg,var(--hero-shade),var(--hero-partial) 44%,transparent);}
  }
  @container workspace (max-width:490px) {.grid{grid-template-columns:1fr;}}
  @media(prefers-reduced-motion:reduce){.card:hover :global(img),.card:focus-visible :global(img){transform:none;}}
</style>
