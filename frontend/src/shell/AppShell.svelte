<script lang="ts">
  import Sidebar from './Sidebar.svelte'
  import Topbar from './Topbar.svelte'
  import GameSwitcher from './GameSwitcher.svelte'
  import type { NavItem, Workspace } from '../lib/nav'
  import type { GameEntry } from '../lib/view'

  // 导航、顶栏和内容区共用布局变量。
  //
  // 这一层只做三件事：摆位置、转发导航回调、把游戏切换器放进导航。
  // 它**不取数据、不调后端**——外壳一旦开始取数，每个页面都要和它抢生命周期。
  // 因此"切换游戏不触发启动/停止"在这里是结构性的：外壳根本没有那类能力。

  export let navGroups: { global: NavItem[]; game: NavItem[] } = { global: [], game: [] }
  export let activeRoute = ''
  export let title = ''
  export let subtitle = ''

  export let games: GameEntry[] | null = null
  export let gamesLoading = false
  export let gamesMessage = ''
  export let activeGameId: string | null = null

  export let status: { game: boolean; server: boolean } | null = null
  export let version = ''

  export let onNavigate: (workspace: Workspace, id: string) => void = () => {}
  export let onSwitchGame: (id: string) => void = () => {}
  let main: HTMLElement
  $: viewKey = [activeRoute, activeGameId].join('/')
  $: if (main && viewKey) main.scrollTop = 0
</script>

<div class="shell" class:overview={activeRoute === 'dashboard'}>
  <Sidebar {navGroups} {activeRoute} {status} {version} {onNavigate}>
    <GameSwitcher
      slot="switcher"
      {games}
      loading={gamesLoading}
      message={gamesMessage}
      {activeGameId}
      onSelect={onSwitchGame}
    />
    <svelte:fragment slot="tools"><slot name="topbar-right" /></svelte:fragment>
  </Sidebar>

  <div class="column">
    <main class="content" tabindex="-1" bind:this={main}>
      <Topbar {title} {subtitle} {activeRoute}/>
      <div class="stack">
        <slot />
      </div>
    </main>
  </div>
</div>

<style>
  .shell {
    display: grid;
    grid-template-rows: auto minmax(0, 1fr);
    grid-template-columns: minmax(0, 1fr);
    height: 100%;
    min-height: 0;
    background: var(--color-app-bg);
  }

  .column {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
  }

  .content {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    overflow-x: hidden;
    container: viewport / inline-size;
    padding-bottom: var(--space-8);
  }

  /* 统一工作区的宽度与面板间距。 */
  .stack {
    display: flex;
    flex-direction: column;
    gap: var(--layout-card-gap);
    width: calc(100% - 2 * var(--layout-pad-x));
    --bleed: max(var(--layout-pad-x), (100cqw - var(--layout-content-max)) / 2);
    max-width: var(--layout-content-max);
    margin-inline: auto;
    container: workspace / inline-size;
  }

  .overview .stack > :global(.stale),.overview .stack > :global(.draft) {margin-block:var(--space-4) 0;}
  @media (prefers-reduced-motion: reduce) {
    .content { scroll-behavior: auto; }
  }
</style>
