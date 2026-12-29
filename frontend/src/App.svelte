<script lang="ts">
  import { onMount, onDestroy, tick } from 'svelte'
  import { api, errText } from './lib/api'
  import type { State } from './lib/types'
  import type { DownloadsView, GameEntry } from './lib/view'
  import { normalizeGames, pickField } from './lib/view'
  import { importerKey, type SettingsSection } from './lib/preferences'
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

  import QuickSearch from './shell/QuickSearch.svelte'
  import AppShell from './shell/AppShell.svelte'
  import StateBlock from './components/StateBlock.svelte'
  import Dashboard from './pages/Dashboard.svelte'
  import Lab from './pages/Lab.svelte'
  import Library from './pages/Library.svelte'
  import Network from './pages/Network.svelte'
  import Servers from './pages/Servers.svelte'
  import SettingsPage from './pages/Settings.svelte'
  import LauncherOptions from './components/LauncherOptions.svelte'
  import Components from './pages/Components.svelte'
  import Packages from './pages/Packages.svelte'
  import Profiles from './pages/Profiles.svelte'
  import Mods from './pages/Mods.svelte'

  import Activity from './pages/Activity.svelte'
  import Diagnostics from './pages/Diagnostics.svelte'
  import DownloadTasks from './pages/DownloadTasks.svelte'
  import LauncherUpdate from './shell/LauncherUpdate.svelte'
  import NavIcon from './shell/NavIcon.svelte'


  let ws: WorkspaceView = createWorkspace()
  let state: State | null = null
  let loading = true
  let fatal = ''

  let games: GameEntry[] | null = null
  let gamesLoading = false
  let gamesMessage = ''

  let readiness: Partial<Record<AppFeature, Readiness>> = {}

  let searchOpen = false
  let searchTrigger: HTMLButtonElement
  let dirty = false
  let snapshotRequest: Promise<void> | null = null
  let pendingRefresh = false
  let panel: 'tasks' | 'updates' | null = null
  let taskButton: HTMLButtonElement
  let updateButton: HTMLButtonElement
  let taskHeading: HTMLHeadingElement
  let updateHeading: HTMLHeadingElement
  let settingsTab: SettingsSection = 'general'
  let draftGame = ''
  let suggestedSRMI = ''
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

  // 后台轮询复用当前请求。用户操作完成后必须再读一次，避免提交前的快照覆盖新状态。
  function refresh(force = true): Promise<void> {
    if (snapshotRequest) {
      if (force) pendingRefresh = true
      return snapshotRequest
    }
    snapshotRequest = (async () => {
      do {
        pendingRefresh = false
        await readSnapshot()
      } while (pendingRefresh)
      snapshotRequest = null
    })()
    return snapshotRequest
  }

  async function readSnapshot() {
    try {
      const next = await api.snapshot()
      if (state && (state.client.path !== next.client.path || state.client.version !== next.client.version || state.client.ready !== next.client.ready)) void loadGames()
      state = next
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
    ws = { ...switchGame(ws, list[0].id), workspace: ws.workspace }
  }

  let gameRequest = 0
  async function loadGames() {
    const request = ++gameRequest
    gamesLoading = true
    try {
      const view = await api.games()
      if (request !== gameRequest) return
      // 只有 ok 才是真实列表：读不到就是读不到，不把空数组当"没有游戏"。
      // pickField / normalizeGames 同时认 Go 的导出字段名与小写 json tag
      //（uiview 没有 tag，internal/app 的 State 有 tag，两种都在用）。
      const field = pickField<unknown[]>(view, [])
      const ok = field.state === 'ok'
      if (ok) games = normalizeGames(field.value)
      gamesMessage = ok ? '' : (field.message ?? '')
      reconcileActiveGame(games)
    } catch (e) {
      if (request !== gameRequest) return
      gamesMessage = errText(e)
    } finally {
      if (request === gameRequest) gamesLoading = false
    }
  }

  let timer: ReturnType<typeof setInterval> | null = null

  function closeSearch() {
    searchOpen = false
    void tick().then(() => searchTrigger?.focus())
  }

  function toggleSearch() {
    panel = null
    if (searchOpen) closeSearch()
    else searchOpen = true
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.isComposing) return
    if (e.key === 'Escape') {
      if (searchOpen) closeSearch()
      else if (panel) closePanel()
    }
    if (featureVisible('search', readiness) && (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      if (!e.repeat) toggleSearch()
    }
  }

  function poll() {
    if (document.hidden) return
    if (!lab || fatal || !state || !['dashboard','server','mods'].includes(route)) void refresh(false)
    void refreshDownloads()
  }

  async function rescan() {
    await Promise.all([refresh(), loadGames()])
  }

  onMount(() => {
    refresh()
    loadGames()
    loadReadiness().then((table) => {
      readiness = table
      void refreshDownloads()
    })
    timer = setInterval(poll, 2000)
    document.addEventListener('visibilitychange', poll)
    window.addEventListener('keydown', onKeydown)
  })

  onDestroy(() => {
    if (timer) clearInterval(timer)
    document.removeEventListener('visibilitychange', poll)
    window.removeEventListener('keydown', onKeydown)
  })

  // ── 派生状态 ────────────────────────────────────────────
  $: activeGame = games?.find((g) => g.id === ws.activeGameId) ?? null
  $: capabilities = activeGame?.capabilities ?? []
  $: nav = visibleNavFor(capabilities, readiness)
  // 当前路由可能因为能力/就绪度变化而不再合法，这里回落到本工作区的默认落点
  $: route = resolveRoute(ws, nav)
  $: currentItem = [...nav.global, ...nav.game].find((item) => item.id === route) ?? null
  $: title = route === 'mods' ? 'MOD 管理' : route === 'profiles' ? '配置档' : currentItem?.label ?? ''
  $: subtitle = route === 'mods' && activeGame
    ? activeGame.name + ' · ' + importerKey(activeGame.id)
    : currentItem?.workspace === 'game' || route === 'settings' ? activeGame?.name ?? '' : ''
  $: lab = capabilities.includes('game-lab')
  let labStatus: { game: boolean; server: boolean } | null = null
  $: status = lab ? labStatus : state && !fatal ? { game: state.running.game, server: state.running.server } : null
  $: navIds = [...nav.global, ...nav.game].map((item) => item.id)
  $: canShowComponents = featureVisible('components', readiness)
  $: canShowPackages = featureVisible('packages', readiness)
  $: if (resourceTab === 'components' && !canShowComponents && canShowPackages) resourceTab = 'packages'
  $: if (resourceTab === 'packages' && !canShowPackages && canShowComponents) resourceTab = 'components'
  $: activeTasks = downloads?.state === 'ok' ? downloads.value.active + downloads.value.queued
    : downloads?.state === 'unavailable' ? 0 : null

  $: gameSettings = navIds.includes('settings') && capabilities.includes('game-settings')
  $: if (route === 'settings' && gameSettings && !dirty) draftGame = activeGame?.id ?? ''
  $: editingDraft = route === 'settings' && settingsTab === 'game' && activeGame?.id === draftGame
  $: targets = [
    ...(gameSettings ? ['gamePath', 'paths'] : []),
    ...(gameSettings && capabilities.includes('external-server') ? ['serverPath', 'httpPort'] : []),
    ...(navIds.includes('settings') && featureVisible('logs', readiness) ? ['diagnostics'] : []),
    ...(canShowComponents ? ['components'] : []),
    ...(canShowPackages ? ['packages'] : []),
    ...(state && featureVisible('updates', readiness) ? ['updates'] : []),
  ]

  async function locate(target: string) {
    if (target === 'server') return go('game', 'server')
    if (!targets.includes(target)) return
    if (target === 'updates') return togglePanel('updates')
    if (target === 'components' || target === 'packages') {
      resourceTab = target
      return go('global', 'resources')
    }
    go('global', 'settings')
    settingsTab = target === 'diagnostics' ? 'advanced' : 'game'
    await tick()
    const field = document.getElementById(target)
    field?.focus()
    field?.scrollIntoView?.({ block: 'center' })
  }

  function choose(kind: string, id: string) {
    searchOpen = false
    if (kind === 'locate') return locate(id)
    if (kind === 'open') openGame(id)
    else go(kind === 'game' ? 'game' : 'global', id)
    void tick().then(() => document.querySelector<HTMLElement>('main')?.focus())
  }

  function go(workspace: Workspace, id: string) {
    if (!nav[workspace].some((item) => item.id === id)) return
    panel = null
    if (id === 'settings' && route !== id) {
      settingsTab = gameSettings && (state?.firstRun || (dirty && draftGame === activeGame?.id)) ? 'game' : 'general'
    }
    ws = workspace === 'global' ? navigateGlobal(ws, id) : navigateGame(ws, id)
  }

  function resumeDraft() {
    if (!draftGame || !games?.some(game => game.id === draftGame)) return
    pickGame(draftGame)
    go('global', 'settings')
    settingsTab = 'game'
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
      <button class="quiet top-action" bind:this={taskButton} aria-label="下载任务" title="下载任务"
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
        <button class="quiet top-action" bind:this={updateButton} title="启动器更新" aria-label={state.update?.available ? '更新，有新版本' : '更新'}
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
          <div class="overlay-body"><LauncherUpdate {state} onRefresh={refresh} visible={panel === 'updates'}
              restartBlock={fatal ? '状态过期，请刷新后再重启。' : dirty ? '请先保存或撤销游戏设置，再重启。' : ''} /></div>
        </section>
      </div>
    {/if}

    {#if featureVisible('search', readiness)}
    <div class="search">
      <button
        class="quiet search-button"
        aria-expanded={searchOpen}
        aria-keyshortcuts="Control+K"
        bind:this={searchTrigger} on:click={toggleSearch}
      >
        <NavIcon name="search" size={16}/><span>搜索</span>
        <span class="kbd mono">Ctrl K</span>
      </button>
      {#if searchOpen}
        <QuickSearch items={[...nav.game, ...nav.global]} games={games ?? []} {targets} select={choose} close={closeSearch}/>
      {/if}
    </div>
    {/if}
  </svelte:fragment>

  {#if fatal || gamesMessage}
    <div class="stale" role="alert">
      <span>{fatal ? (state ? '当前显示上次读取的状态。' : '无法读取启动器状态。') + fatal : '游戏列表读取失败。' + gamesMessage}</span>
      <button on:click={rescan}>重试</button>
    </div>
  {/if}
  {#if dirty && !editingDraft}
    <button class="draft" on:click={resumeDraft} disabled={!games?.some(game => game.id === draftGame)}>
      {games?.find(game => game.id === draftGame)?.name ?? '游戏'}设置有未保存的更改 · 继续编辑
    </button>
  {/if}
  {#if fatal && !state}
    <StateBlock state="error" title="与后端通信失败" />
  {:else if loading}
    <StateBlock state="loading" title="正在读取状态" />
  {:else if state}
    {#if lab && activeGame && (route === 'dashboard' || route === 'server')}
      {#key activeGame.id + route}
        <Lab gameId={activeGame.id} title={activeGame.name} server={route === 'server'}
          onStatus={(value) => labStatus = value} onMods={() => go('game', 'mods')}/>
      {/key}
    {:else if route === 'dashboard'}
      {#key activeGame?.id}
        <Dashboard {state} game={activeGame} stale={!!fatal || !!gamesMessage} onRefresh={rescan} {navIds} onNavigate={go} onLocate={locate}/>
      {/key}
    {:else if route === 'library'}
      <Library
        {games}
        loading={gamesLoading}
        message={gamesMessage}
        activeGameId={ws.activeGameId}
        onSelect={openGame}
        onRefresh={rescan}
      />
    {:else if route === 'profiles'}
      <Profiles onRefresh={rescan} blocked={dirty ? '请先保存或撤销设置草稿。' : fatal || !state ? '状态不可用，请刷新。' : state.running.game || state.running.session || state.running.sessionPhase === 'unknown' ? '请在游戏和会话结束后切换配置。' : ''} />
    {:else if route === 'mods'}
      {#key activeGame?.id}
        <Mods gameId={lab ? activeGame?.id : ''} />
      {/key}
    {:else if route === 'resources'}
      {#if canShowComponents || canShowPackages}
        <svelte:component this={resourceTab === 'components' && canShowComponents ? Components : Packages}>
          <nav class="segments" aria-label="资源分类">
            {#if canShowComponents}
              <button aria-pressed={resourceTab === 'components'} on:click={() => (resourceTab = 'components')}>组件</button>
            {/if}
            {#if canShowPackages}
              <button aria-pressed={resourceTab === 'packages'} on:click={() => (resourceTab = 'packages')}>包</button>
            {/if}
          </nav>
        </svelte:component>
      {/if}
    {:else if route === 'server'}
      <Servers {state} stale={!!fatal} onRefresh={refresh} />
    {:else if route === 'activity'}
      <Activity />
    {:else if route === 'tasks'}
      <DownloadTasks view={downloads} onRefresh={refreshDownloads} />
    {/if}
    {#if route === 'settings' || dirty}
      <!-- 切换页面时保留编辑中的表单，避免切换分类或游戏时丢失草稿。 -->
      <div hidden={route !== 'settings'}>
        <LauncherOptions id={activeGame?.id ?? 'hsr'} title={activeGame?.name ?? '崩坏：星穹铁道'}
          visible={route === 'settings'} {state} gameSettings={gameSettings && (!dirty || draftGame === activeGame?.id)}
          bind:tab={settingsTab} bind:suggestion={suggestedSRMI} diagnostics={featureVisible('logs', readiness)}>
          {#if gameSettings || dirty}
            <SettingsPage {state} {capabilities} {suggestedSRMI} onRefresh={refresh} stale={!!fatal} bind:dirty />
          {/if}
          <svelte:fragment slot="diagnostics">
            {#if capabilities.includes('network-hook')}<Network {state} />{/if}
            <Diagnostics />
          </svelte:fragment>
        </LauncherOptions>
      </div>
    {/if}
  {/if}
</AppShell>

<style>
  .draft { color: var(--warn); text-align: left; }
  .stale { display: flex; align-items: center; justify-content: space-between; gap: 12px; color: var(--warn); overflow-wrap: anywhere; }
  .stale button { flex: none; }

  .top-action, .search-button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: var(--space-2);
    height: var(--control-height);
    padding: 0 10px;
    font-size: var(--text-control);
    color: var(--color-text-secondary);
  }
  .top-action[aria-expanded=true], .search-button[aria-expanded=true] {
    color: var(--color-text);
    border-color: var(--color-border-brand);
    background: var(--color-brand-soft);
  }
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

  @media (max-width: 980px) {
    .kbd { display: none; }
  }
</style>
