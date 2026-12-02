<script lang="ts">
  import { onMount, onDestroy } from 'svelte'
  import { api, errText } from './lib/api'
  import type { State } from './lib/types'
  import type { GameEntry } from './lib/view'
  import { normalizeGames, pickField } from './lib/view'
  import { parseReadiness } from './lib/readiness'
  import type { AppFeature, Readiness, Workspace } from './lib/nav'
  import { DEFAULT_GAME_ROUTE, visibleNavFor } from './lib/nav'
  import {
    createWorkspace,
    navigateGame,
    navigateGlobal,
    resolveRoute,
    switchGame,
    type WorkspaceView,
  } from './lib/workspace'

  import AppShell from './shell/AppShell.svelte'
  import StateBlock from './components/StateBlock.svelte'
  import Dashboard from './pages/Dashboard.svelte'
  import Library from './pages/Library.svelte'
  import Network from './pages/Network.svelte'
  import Servers from './pages/Servers.svelte'
  import SettingsPage from './pages/Settings.svelte'
  import Components from './pages/Components.svelte'
  import Packages from './pages/Packages.svelte'
  import Profiles from './pages/Profiles.svelte'
  import Mods from './pages/Mods.svelte'

  // 应用装配层：把外壳、导航模型、工作区状态和现有页面接起来。
  //
  // 三条硬要求（任务书 §4）在这里落地：
  //   1. 切换游戏不得终止/重置后台任务 → switchGame 是纯状态变更，本文件里
  //      没有任何启动/停止调用跟着游戏走；
  //   2. 不得自动启动或停止游戏 → 装配层只在挂载时读快照，不做动作；
  //   3. 保留每个游戏的导航状态 → routeByGame 由 workspace store 维护。
  //
  // 页面映射（P3）：
  //   dashboard → Dashboard（P3 新增，替代 P2 复用的 Home）
  //   library → Library（P3 新增，替代占位）
  //   components / packages → Components（packages 暂复用）
  //   game-settings → Settings + Network（原 Network 已并入本页）
  //   settings → Settings
  //   logs / server → Servers（暂复用，日志读取已在其中）
  //   其余 → StateBlock，注明将在后续阶段实现
  //
  // Home.svelte 保留不删：它是 P3 之后回归对照的参照物（见 P3 验收清单 F1）。

  /** 顶栏副标题。空字符串表示不显示。 */
  const SUBTITLES: Record<string, string> = {
    dashboard: '启动与状态',
    library: '安装与切换',
    profiles: '存档与路径快照',
    mods: '注入与启用状态',
    components: '版本与来源',
    packages: '版本与来源',
    'game-settings': '路径、代理与开关',
    settings: '路径与开关',
    logs: '会话与代理日志',
    server: '版本与运行配置',
  }

  /** 尚未实现的页面：给出"什么时候会有"，而不是一句"操作失败"。 */
  const PLACEHOLDERS: Record<string, { title: string; note: string }> = {
    downloads: {
      title: '下载',
      note: '下载队列后端已就绪（54 项测试），界面将在 P5 实现。',
    },
    updates: {
      title: '更新',
      note: '独立更新页将在 P5 实现。当前可在「组件」页检查、下载与应用更新。',
    },
    activity: {
      title: '活动',
      note: '活动流界面将在 P5 实现。当前可在总览页看到最近记录。',
    },
    search: {
      title: '搜索',
      note: '全局搜索将在 P6 实现。',
    },
  }

  let ws: WorkspaceView = createWorkspace()
  let state: State | null = null
  let loading = true
  let fatal = ''

  let games: GameEntry[] | null = null
  let gamesLoading = false
  let gamesMessage = ''

  let readiness: Partial<Record<AppFeature, Readiness>> = {}

  let searchOpen = false

  async function refresh() {
    try {
      state = await api.snapshot()
      fatal = ''
    } catch (e) {
      fatal = errText(e)
    } finally {
      loading = false
    }
  }

  /**
   * 就绪度。绑定可能还不存在（后端子代理在加 Features），
   * 因此这里三重兜底：方法缺失、调用抛错、解析不出 → 一律 {}。
   * {} 的语义是"全部 supported"，刻意不隐藏任何入口。
   */
  async function loadReadiness(): Promise<Partial<Record<AppFeature, Readiness>>> {
    try {
      const fn = (api as { features?: () => Promise<unknown> }).features
      if (typeof fn !== 'function') return {}
      return parseReadiness(await fn())
    } catch {
      return {}
    }
  }

  /** 切到该游戏上次的页面；游戏列表变化后校正当前选中项。 */
  function reconcileActiveGame(list: GameEntry[] | null) {
    if (!list || !list.length) return
    if (ws.activeGameId && list.some((g) => g.id === ws.activeGameId)) return
    ws = switchGame(ws, list[0].id)
  }

  async function loadGames() {
    gamesLoading = true
    try {
      const view = await api.games()
      // 只有 ok 才是真实列表：读不到就是读不到，不把空数组当"没有游戏"。
      // pickField / normalizeGames 同时认 Go 的导出字段名与小写 json tag
      //（uiview 没有 tag，internal/app 的 State 有 tag，两种都在用）。
      const field = pickField<unknown[]>(view, [])
      const ok = field.state === 'ok'
      games = ok ? normalizeGames(field.value) : null
      gamesMessage = ok ? '' : (field.message ?? '')
      reconcileActiveGame(games)
    } catch (e) {
      games = null
      gamesMessage = errText(e)
    } finally {
      gamesLoading = false
    }
  }

  let timer: ReturnType<typeof setInterval> | null = null

  function onKeydown(e: KeyboardEvent) {
    // Ctrl+K 只是快捷键占位：真正的搜索在 P6。这里只开关提示层。
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      searchOpen = !searchOpen
    }
  }

  onMount(() => {
    refresh()
    loadGames()
    loadReadiness().then((table) => (readiness = table))
    timer = setInterval(refresh, 2000)
    window.addEventListener('keydown', onKeydown)
  })

  onDestroy(() => {
    if (timer) clearInterval(timer)
    window.removeEventListener('keydown', onKeydown)
  })

  // ── 派生状态 ────────────────────────────────────────────
  $: activeGame = games?.find((g) => g.id === ws.activeGameId) ?? null
  $: capabilities = activeGame?.capabilities ?? []
  $: nav = visibleNavFor(capabilities, readiness)
  // 当前路由可能因为能力/就绪度变化而不再合法，这里回落到本工作区的默认落点
  $: route = resolveRoute(ws, nav)
  $: currentItem = [...nav.global, ...nav.game].find((item) => item.id === route) ?? null
  $: title = currentItem?.label ?? ''
  $: subtitle = SUBTITLES[route] ?? ''
  $: status = state ? { game: state.running.game, server: state.running.server } : null
  $: placeholder = PLACEHOLDERS[route] ?? null
  // 当前可见路由 id 的集合。快捷入口据此过滤：做不到的事不出现在快捷区。
  $: navIds = [...nav.global, ...nav.game].map((item) => item.id)

  function go(workspace: Workspace, id: string) {
    ws = workspace === 'global' ? navigateGlobal(ws, id) : navigateGame(ws, id)
  }

  function pickGame(id: string) {
    // 纯状态变更：不启动、不停止、不清空任何后台任务
    ws = switchGame(ws, id)
  }

  /** 从游戏库选游戏：切换后回到该游戏的总览（库的语义是"进这个游戏"）。 */
  function openGame(id: string) {
    ws = navigateGame(switchGame(ws, id), DEFAULT_GAME_ROUTE)
  }
</script>

<AppShell
  navGroups={nav}
  activeRoute={route}
  {title}
  {subtitle}
  {games}
  {gamesLoading}
  {gamesMessage}
  activeGameId={ws.activeGameId}
  {status}
  version={state?.version ?? ''}
  onNavigate={go}
  onSwitchGame={pickGame}
>
  <svelte:fragment slot="topbar-right">
    <div class="search">
      <button
        class="quiet search-button"
        aria-expanded={searchOpen}
        aria-keyshortcuts="Control+K"
        on:click={() => (searchOpen = !searchOpen)}
      >
        <span>搜索</span>
        <span class="kbd mono">Ctrl K</span>
      </button>

      {#if searchOpen}
        <div class="search-pop">
          <StateBlock
            state="unavailable"
            title="全局搜索"
            message="快捷键已接通，检索本身将在 P6 实现。"
          />
        </div>
      {/if}
    </div>
  </svelte:fragment>

  {#if fatal}
    <StateBlock state="error" title="与后端通信失败" message={fatal} />
  {:else if loading}
    <StateBlock state="loading" title="正在读取状态" />
  {:else if state}
    {#if route === 'dashboard'}
      <Dashboard {state} game={activeGame} onRefresh={refresh} {navIds} onNavigate={go} />
    {:else if route === 'library'}
      <Library
        {games}
        loading={gamesLoading}
        message={gamesMessage}
        activeGameId={ws.activeGameId}
        onSelect={openGame}
      />
    {:else if route === 'profiles'}
      <Profiles />
    {:else if route === 'mods'}
      <Mods />
    {:else if route === 'components'}
      <Components {state} />
    {:else if route === 'packages'}
      <Packages />
    {:else if route === 'game-settings'}
      <SettingsPage {state} onRefresh={refresh} />
      <Network {state} />
    {:else if route === 'settings'}
      <SettingsPage {state} onRefresh={refresh} />
    {:else if route === 'logs' || route === 'server'}
      <Servers {state} onRefresh={refresh} />
    {:else if placeholder}
      <StateBlock state="unavailable" title={placeholder.title} message={placeholder.note} />
    {:else}
      <StateBlock state="unavailable" title={title} message="该页面尚未实现。" />
    {/if}
  {/if}
</AppShell>

<style>
  .search {
    position: relative;
  }

  .search-button {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: 6px 10px;
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
  }

  .kbd {
    padding: 1px 5px;
    border: 1px solid var(--color-border);
    border-radius: var(--space-1);
    font-size: var(--text-xs);
    color: var(--color-text-muted);
  }

  .search-pop {
    position: absolute;
    top: calc(100% + var(--space-2));
    right: 0;
    z-index: var(--z-popover);
    width: 340px;
    padding: var(--space-2);
    border: 1px solid var(--color-border-strong);
    border-radius: var(--radius-card);
    background: var(--color-base-bg);
    box-shadow: 0 16px 40px var(--color-scrim);
  }

  @media (max-width: 1180px) {
    .kbd { display: none; }
  }
</style>
