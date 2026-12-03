<script lang="ts">
  import { onMount, onDestroy, tick } from 'svelte'
  import { api, errText } from './lib/api'
  import type { State } from './lib/types'
  import type { DownloadsView, GameEntry } from './lib/view'
  import { normalizeGames, pickField } from './lib/view'
  import { parseReadiness } from './lib/readiness'
  import type { AppFeature, Readiness, Workspace } from './lib/nav'
  import { DEFAULT_GAME_ROUTE, featureVisible, visibleNavFor } from './lib/nav'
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

  import Activity from './pages/Activity.svelte'
  import Diagnostics from './pages/Diagnostics.svelte'
  import DownloadTasks from './pages/DownloadTasks.svelte'
  import LauncherUpdate from './shell/LauncherUpdate.svelte'
  import NavIcon from './shell/NavIcon.svelte'

  const SUBTITLES: Record<string, string> = {
    dashboard: '启动与状态',
    library: '安装与切换',
    profiles: '存档与路径快照',
    mods: '注入与启用状态',
    resources: '组件与包',
    server: '版本与运行配置',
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
  let panel: 'tasks' | 'updates' | null = null
  let taskButton: HTMLButtonElement
  let updateButton: HTMLButtonElement
  let taskHeading: HTMLHeadingElement
  let updateHeading: HTMLHeadingElement
  let advanced = false
  let resourceTab: 'components' | 'packages' = 'components'
  let downloads: DownloadsView | null = null
  let downloadRequest: Promise<void> | null = null

  function refreshDownloads() {
    if (!featureVisible('downloads', readiness)) return Promise.resolve()
    return downloadRequest ??= loadDownloads().finally(() => (downloadRequest = null))
  }

  async function loadDownloads() {
    try {
      downloads = pickField(await api.downloads(), { active: 0, queued: 0, tasks: [] })
    } catch (e) {
      downloads = { state: 'error', value: { active: 0, queued: 0, tasks: [] }, message: errText(e) }
    }
  }

  function closePanel() {
    const trigger = panel === 'tasks' ? taskButton : updateButton
    panel = null
    trigger?.focus()
  }

  async function togglePanel(next: 'tasks' | 'updates') {
    if (panel === next) {
      closePanel()
      return
    }
    panel = next
    searchOpen = false
    await tick()
    const heading = next === 'tasks' ? taskHeading : updateHeading
    heading?.focus()
  }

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
    if (e.key === 'Escape' && panel) closePanel()
    if (!featureVisible('search', readiness)) return
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      searchOpen = !searchOpen
    }
  }

  onMount(() => {
    refresh()
    loadGames()
    loadReadiness().then((table) => {
      readiness = table
      void refreshDownloads()
    })
    timer = setInterval(() => {
      void refresh()
      void refreshDownloads()
    }, 2000)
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
  $: navIds = [...nav.global, ...nav.game].map((item) => item.id)
  $: canShowComponents = featureVisible('components', readiness)
  $: canShowPackages = featureVisible('packages', readiness)
  $: if (resourceTab === 'components' && !canShowComponents && canShowPackages) resourceTab = 'packages'
  $: if (resourceTab === 'packages' && !canShowPackages && canShowComponents) resourceTab = 'components'
  $: activeTasks = downloads?.state === 'ok' ? downloads.value.active + downloads.value.queued
    : downloads?.state === 'unavailable' ? 0 : null

  function go(workspace: Workspace, id: string) {
    if (!nav[workspace].some((item) => item.id === id)) return
    panel = null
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
    {#if navIds.includes('tasks')}
      <button class="quiet top-action" bind:this={taskButton} aria-label="下载任务"
        aria-expanded={panel === 'tasks'} aria-controls={panel === 'tasks' ? 'task-drawer' : undefined}
        on:click={() => togglePanel('tasks')}>
        <NavIcon name="downloads" />
        {#if activeTasks !== null}<span class="mono" aria-label={`${activeTasks} 项进行中或排队`}>{activeTasks}</span>{/if}
      </button>
      {#if panel === 'tasks'}
        <aside class="task-drawer panel" id="task-drawer" aria-labelledby="drawer-heading">
          <header class="panel-title">
            <h2 id="drawer-heading" tabindex="-1" bind:this={taskHeading}>下载任务</h2>
            <button class="quiet" on:click={closePanel}>关闭</button>
          </header>
          <div class="overlay-body">
            <DownloadTasks view={downloads} onRefresh={refreshDownloads} summary />
            <button class="quiet" on:click={async () => {
              go('global', 'tasks')
              await tick()
              document.getElementById('task-center-heading')?.focus()
            }}>打开任务中心</button>
          </div>
        </aside>
      {/if}
    {/if}

    {#if featureVisible('updates', readiness) && state}
      <div class="search">
        <button class="quiet top-action" bind:this={updateButton} aria-label={state.update?.available ? '更新，有新版本' : '更新'}
          aria-expanded={panel === 'updates'} aria-controls="update-panel"
          on:click={() => togglePanel('updates')}>
          <NavIcon name="updates" />
          {#if state.update?.available}<span class="tag" data-tone="warn">新版本</span>{/if}
        </button>
        <section class="search-pop updates-pop" id="update-panel" aria-labelledby="update-heading" hidden={panel !== 'updates'}>
          <header class="panel-title">
            <h2 id="update-heading" tabindex="-1" bind:this={updateHeading}>启动器更新</h2>
            <button class="quiet" on:click={closePanel}>关闭</button>
          </header>
          <div class="overlay-body"><LauncherUpdate {state} onRefresh={refresh} /></div>
        </section>
      </div>
    {/if}

    {#if featureVisible('search', readiness)}
    <div class="search">
      <button
        class="quiet search-button"
        aria-expanded={searchOpen}
        aria-keyshortcuts="Control+K"
        on:click={() => { panel = null; searchOpen = !searchOpen }}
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
    {/if}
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
    {:else if route === 'resources'}
      <nav class="section-switch" aria-label="资源分类">
        {#if canShowComponents}
          <button class="quiet" aria-pressed={resourceTab === 'components'} on:click={() => (resourceTab = 'components')}>组件</button>
        {/if}
        {#if canShowPackages}
          <button class="quiet" aria-pressed={resourceTab === 'packages'} on:click={() => (resourceTab = 'packages')}>包</button>
        {/if}
      </nav>
      {#if resourceTab === 'components' && canShowComponents}
        <Components />
      {:else if canShowPackages}
        <Packages />
      {/if}
    {:else if route === 'settings'}
      <h1>设置</h1>
      <section class="panel" aria-labelledby="application-settings">
        <div class="panel-title"><h2 id="application-settings">应用设置</h2></div>
        <div class="overlay-body">
          <p>启动器版本 <span class="mono">{state.version}</span></p>
          {#if featureVisible('logs', readiness)}
            <button class="quiet" aria-expanded={advanced} on:click={() => (advanced = !advanced)}>高级 · 诊断</button>
          {/if}
        </div>
      </section>
      {#if advanced && featureVisible('logs', readiness)}
        <Diagnostics />
        {#if capabilities.includes('network-hook')}
          <Network {state} />
        {/if}
      {/if}
      {#if capabilities.includes('game-settings')}
        {#key activeGame?.id}
          <SettingsPage {state} {capabilities} onRefresh={refresh} />
        {/key}
      {/if}
    {:else if route === 'server'}
      <Servers {state} onRefresh={refresh} />
    {:else if route === 'activity'}
      <Activity />
    {:else if route === 'tasks'}
      <h1 id="task-center-heading" tabindex="-1">任务中心</h1>
      <DownloadTasks view={downloads} onRefresh={refreshDownloads} />
    {/if}
  {/if}
</AppShell>

<style>
  .top-action, .section-switch { display: flex; align-items: center; gap: var(--space-2); }
  .section-switch [aria-pressed='true'] { background: var(--color-brand-soft); color: var(--color-text); }
  .task-drawer {
    position: fixed;
    z-index: var(--z-popover);
    inset: var(--layout-topbar-h) 0 0 auto;
    width: min(420px, 100vw);
    overflow: auto;
    box-shadow: 0 16px 40px var(--color-scrim);
  }
  .search-pop.updates-pop { width: min(480px, 90vw); max-height: 75vh; overflow: auto; }
  .overlay-body { display: grid; gap: var(--space-3); padding: var(--space-3); }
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
