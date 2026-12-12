<script lang="ts">
  import Sidebar from './Sidebar.svelte'
  import Topbar from './Topbar.svelte'
  import GameSwitcher from './GameSwitcher.svelte'
  import type { NavItem, Workspace } from '../lib/nav'
  import type { GameEntry } from '../lib/view'

  // 应用外壳：侧栏 224 + 顶栏 64 + 内容区。
  //
  // 这一层只做三件事：摆位置、转发导航回调、把游戏切换器放进侧栏。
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
  $: if (main && activeRoute) main.scrollTop = 0
</script>

<div class="shell">
  <Sidebar {navGroups} {activeRoute} {status} {version} {onNavigate}>
    <GameSwitcher
      slot="switcher"
      {games}
      loading={gamesLoading}
      message={gamesMessage}
      {activeGameId}
      onSelect={onSwitchGame}
    />
  </Sidebar>

  <div class="column">
    <Topbar {title} {subtitle}>
      <svelte:fragment slot="right">
        <slot name="topbar-right" />
      </svelte:fragment>
    </Topbar>

    <main class="content" tabindex="-1" bind:this={main}>
      <div class="stack">
        <slot />
      </div>
    </main>
  </div>
</div>

<style>
  .shell {
    display: grid;
    grid-template-columns: var(--layout-sidebar-w) minmax(0, 1fr);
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
    padding: var(--layout-pad-y) var(--layout-pad-x);
  }

  /* gap 16 由这层承担：页面自己不用再写 margin，
     也不会因为某个页面漏写而出现间距不一致。 */
  .stack {
    display: flex;
    flex-direction: column;
    gap: var(--layout-card-gap);
    width: 100%;
    /* 超宽屏（≥1920）不让内容拉成一条长带：上限 1680，左对齐不居中 */
    max-width: 1680px;
  }

  /* 窄屏（1100×700 是验收下限）：收紧内边距，把宽度留给内容 */
  @media (max-width: 1180px) {
    .content { padding: var(--space-6) var(--space-5); }
  }

  /* 宽屏（1920 起）：放宽留白，密度保持宽松 */
  @media (min-width: 1920px) {
    .content { padding: var(--space-8) var(--space-10); }
  }

  @media (prefers-reduced-motion: reduce) {
    .content { scroll-behavior: auto; }
  }
</style>
