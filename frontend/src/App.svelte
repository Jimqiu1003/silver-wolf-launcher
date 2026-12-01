<script lang="ts">
  import { onMount, onDestroy } from 'svelte'
  import { api, errText } from './lib/api'
  import type { State } from './lib/types'
  import Home from './pages/Home.svelte'
  import Network from './pages/Network.svelte'
  import Servers from './pages/Servers.svelte'
  import SettingsPage from './pages/Settings.svelte'
  import Components from './pages/Components.svelte'

  type Tab = 'home' | 'network' | 'servers' | 'components' | 'settings'

  const nav: { id: Tab; label: string; sub: string }[] = [
    { id: 'home', label: '总览', sub: '启动与状态' },
    { id: 'network', label: '网络', sub: '代理与请求' },
    { id: 'servers', label: '服务端', sub: '版本与运行配置' },
    { id: 'components', label: '组件', sub: '版本与来源' },
    { id: 'settings', label: '设置', sub: '路径与开关' },
  ]

  let tab: Tab = 'home'
  let state: State | null = null
  let loading = true
  let fatal = ''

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

  let timer: ReturnType<typeof setInterval> | null = null
  onMount(() => {
    refresh()
    timer = setInterval(refresh, 2000)
  })
  onDestroy(() => { if (timer) clearInterval(timer) })
</script>

<div class="shell">
  <aside class="rail">
    <div class="brand">
      <div class="mark">银狼</div>
      <div class="mark-sub mono">SILVER WOLF</div>
    </div>

    <nav>
      {#each nav as item}
        <button
          class="nav-item"
          class:active={tab === item.id}
          on:click={() => (tab = item.id)}
        >
          <span class="nav-label">{item.label}</span>
          <span class="nav-sub">{item.sub}</span>
        </button>
      {/each}
    </nav>

    <div class="rail-foot">
      {#if state}
        <div class="foot-row">
          <span class="dot" data-tone={state.running.game ? 'ok' : undefined} />
          <span>游戏 {state.running.game ? '运行中' : '未运行'}</span>
        </div>
        <div class="foot-row">
          <span class="dot" data-tone={state.running.server ? 'ok' : undefined} />
          <span>服务端 {state.running.server ? '运行中' : '未运行'}</span>
        </div>
      {/if}
      <div class="foot-note mono">v{state?.version ?? '—'}</div>
    </div>
  </aside>

  <main class="content">
    {#if fatal}
      <div class="banner bad">与后端通信失败：{fatal}</div>
    {:else if loading}
      <div class="hint">正在读取状态…</div>
    {:else if state}
      {#if tab === 'home'}
        <Home {state} onRefresh={refresh} />
      {:else if tab === 'network'}
        <Network {state} />
      {:else if tab === 'servers'}
        <Servers {state} onRefresh={refresh} />
      {:else if tab === 'components'}
        <Components {state} />
      {:else}
        <SettingsPage {state} onRefresh={refresh} />
      {/if}
    {/if}
  </main>
</div>

<style>
  .shell {
    display: grid;
    grid-template-columns: 232px 1fr;
    height: 100%;
  }

  .rail {
    display: flex;
    flex-direction: column;
    padding: 26px 14px 18px;
    border-right: 1px solid var(--line-soft);
    background: var(--color-base-bg);
  }

  .brand { padding: 0 12px 26px; }
  .mark {
    font-size: 19px;
    font-weight: 600;
    letter-spacing: 0.14em;
  }
  .mark-sub {
    margin-top: 3px;
    font-size: 10px;
    letter-spacing: 0.22em;
    color: var(--dim);
  }

  nav { display: flex; flex-direction: column; gap: 2px; }

  .nav-item {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 1px;
    padding: 9px 12px;
    border: 1px solid transparent;
    background: transparent;
    border-radius: var(--r-sm);
    text-align: left;
  }
  .nav-item:hover { background: var(--color-surface-hover); border-color: transparent; }
  .nav-item.active { background: var(--accent-soft); border-color: var(--color-border-brand); }
  .nav-label { font-size: 14px; }
  .nav-sub { font-size: 11px; color: var(--dim); }
  .nav-item.active .nav-sub { color: var(--color-brand-hover); }

  .rail-foot {
    margin-top: auto;
    padding: 16px 12px 0;
    border-top: 1px solid var(--line-soft);
    font-size: 12px;
    color: var(--muted);
  }
  .foot-row { display: flex; align-items: center; gap: 8px; margin-bottom: 6px; }
  .foot-note { margin-top: 10px; font-size: 11px; color: var(--dim); }

  .content {
    overflow: auto;
    padding: 34px 40px 48px;
  }

  .hint { color: var(--muted); }

  .banner {
    padding: 12px 16px;
    border-radius: var(--r-sm);
    border: 1px solid var(--color-danger-border);
    background: var(--color-danger-soft);
    color: var(--bad);
    font-size: 13px;
  }
</style>








