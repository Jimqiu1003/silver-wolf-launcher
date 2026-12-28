<script lang="ts">
  import { onMount, tick } from 'svelte'
  import type { NavItem } from '../lib/nav'
  import type { GameEntry } from '../lib/view'
  import NavIcon from './NavIcon.svelte'

  export let items: NavItem[]
  export let games: GameEntry[]
  export let targets: string[]
  export let select: (kind: string, id: string) => void
  export let close: () => void
  let query = ''
  let index = 0
  let input: HTMLInputElement
  let dialog: HTMLDialogElement

  const locations = [
    ['gamePath', '客户端目录', '路径 安装 game'],
    ['serverPath', '服务端目录', '路径 server'],
    ['httpPort', '端口设置', 'http udp proxy'],
    ['diagnostics', '诊断与日志', 'logs 网络 会话'],
    ['components', '组件', 'components'],
    ['packages', '包管理', 'packages'],
    ['updates', '启动器更新', 'updates 升级 回退'],
  ]

  $: entries = [
    ...items.map(i => ({ label: i.label, kind: i.workspace, id: i.id, hint: '页面', icon: i.id === 'tasks' ? 'downloads' : i.id, keys: i.id === 'tasks' ? '下载 downloads' : '' })),
    ...games.map(g => ({ label: g.name, kind: 'open', id: g.id, hint: '游戏', icon: 'library', keys: '' })),
    ...locations.filter(([id]) => targets.includes(id)).map(([id, label, keys]) =>
      ({ label, kind: 'locate', id, hint: '直达', icon: id === 'updates' ? id : 'settings', keys })),
  ]
  $: matches = entries.filter(e => query.trim().toLowerCase().split(/\s+/).every(word =>
    [e.label, e.keys, e.id].join(' ').toLowerCase().includes(word)))
  $: if (index >= matches.length && index > 0) index = 0

  onMount(() => {
    if (dialog.showModal) dialog.showModal()
    else dialog.open = true
    input.focus()
  })

  async function keydown(event: KeyboardEvent) {
    if (event.isComposing || !matches.length) return
    if (event.key === 'Enter') {
      event.preventDefault()
      select(matches[index].kind, matches[index].id)
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      index = (index + (event.key === 'ArrowDown' ? 1 : -1) + matches.length) % matches.length
      await tick()
      document.getElementById('result-' + index)?.scrollIntoView?.({ block: 'nearest' })
    }
  }
</script>

<dialog bind:this={dialog} on:cancel|preventDefault={close} aria-label="快捷搜索">
  <div class="head">
    <input type="text" role="combobox" aria-expanded="true" aria-label="搜索页面、游戏和设置"
      placeholder="搜索页面、游戏和设置" aria-controls="results"
      aria-activedescendant={matches.length ? 'result-' + index : undefined}
      bind:this={input} bind:value={query} on:input={() => index = 0} on:keydown={keydown} />
    <button class="quiet" on:click={close}>Esc</button>
  </div>
  <div role="listbox" aria-label="搜索结果" id="results">
    {#each matches as entry, i}
      <button role="option" tabindex="-1" aria-selected={index === i} id={'result-' + i}
        on:click={() => select(entry.kind, entry.id)}>
        <NavIcon name={entry.icon}/>{entry.label}<small>{entry.hint}</small>
      </button>
    {/each}
  </div>
  {#if !matches.length}<p role="status">没有匹配结果，请换个关键词。</p>{/if}
  <footer>↑ ↓ 选择　 Enter 打开　 Esc 关闭</footer>
</dialog>

<style>
  dialog { width: min(540px, 88vw); margin: 12vh auto auto; padding: 10px; color: var(--text);
    background: var(--panel); border: 1px solid var(--color-border-strong); border-radius: var(--radius-hero);
    box-shadow: 0 24px 90px var(--color-scrim); }
  dialog::backdrop { background: var(--color-scrim); }
  .head, [role=option] { display: flex; align-items: center; gap: 12px; }
  .head { padding: 6px; }
  input { font-size: 16px; }
  #results { max-height: 45vh; overflow: auto; margin-top: 6px; }
  [role=option] { width: 100%; padding: 10px 14px; background: none; border-color: transparent; }
  [aria-selected=true] { background: var(--accent-soft); color: var(--color-brand-hover); }
  small { margin-left: auto; color: var(--muted); }
  footer, p { color: var(--muted); font-size: 12px; padding: 12px 12px 4px; }
</style>
