<script lang="ts">
  // 测试夹具：Svelte 4 的具名插槽无法通过 render(props) 传入，
  // 因此用这个宿主把 slot 内容包一层，让 AppShell 的插槽转发能被真实渲染。
  // 只用于测试，不进入应用代码路径。
  import AppShell from './AppShell.svelte'
  import type { NavItem, Workspace } from '../lib/nav'
  import type { GameEntry } from '../lib/view'

  export let navGroups: { global: NavItem[]; game: NavItem[] } = { global: [], game: [] }
  export let activeRoute = ''
  export let title = ''
  export let games: GameEntry[] | null = null
  export let gamesLoading = false
  export let activeGameId: string | null = null
  export let onNavigate: (workspace: Workspace, id: string) => void = () => {}
  export let onSwitchGame: (id: string) => void = () => {}
</script>

<AppShell
  {navGroups}
  {activeRoute}
  {title}
  {games}
  {gamesLoading}
  {activeGameId}
  {onNavigate}
  {onSwitchGame}
>
  <svelte:fragment slot="topbar-right">
    <button class="quiet">搜索</button>
  </svelte:fragment>

  <p class="content-probe">内容区</p>
</AppShell>
