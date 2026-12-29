<script lang="ts">
  import { onMount,tick } from 'svelte'
  import { errText } from '../lib/api'
  import NavIcon from '../shell/NavIcon.svelte'

  export let read: () => Promise<string>
  let text = '', filter = '', error = ''
  let loading = false, paused = false, disposed = false, follow = true
  let output: HTMLTextAreaElement
  $: needle = filter.trim().toLowerCase()
  $: lines = text ? text.split('\n').filter(line => line.toLowerCase().includes(needle)) : []
  async function refresh() {
    if (disposed || loading) return
    loading = true
    try {
      const value = await read()
      if (disposed) return
      error = ''
      if (text !== value) {
        text = value || ''
        await tick()
        if (output && follow && !filter) output.scrollTop = output.scrollHeight
      }
    } catch (e) {
      if (!disposed) { text = ''; error = errText(e) }
    } finally { loading = false }
  }
  onMount(() => {
    void refresh()
    const id = setInterval(() => {
      if (!document.hidden && !paused) void refresh()
    },3000)
    return () => { disposed = true; clearInterval(id) }
  })
</script>

<section class="console" aria-label="服务端日志">
  <header>
    <strong><NavIcon name="logs" size={16}/>服务端日志</strong>
    <input type="search" placeholder="筛选日志" aria-label="筛选日志" bind:value={filter}/>
    <span class="dim">{lines.length} 行</span>
    <button class="quiet" aria-pressed={paused} on:click={() => { paused=!paused; if(!paused) void refresh() }}>
      {paused ? '继续刷新' : '暂停刷新'}
    </button>
    <button class="quiet" disabled={loading} on:click={refresh}>刷新日志</button>
  </header>
  {#if error}
    <p role="alert">{error}</p>
  {:else}
    <textarea class="log" bind:this={output} aria-label="日志内容" readonly spellcheck="false" rows="10"
      on:scroll={() => {follow = output.scrollHeight - output.scrollTop - output.clientHeight < 30}}
      value={lines.join('\n') || (text ? '没有匹配的日志' : loading ? '正在读取…' : '暂无日志')}></textarea>
  {/if}
</section>

<style>
  .console {border-top:1px solid var(--line);min-width:0;}
  header,strong {display:flex;align-items:center;gap:10px;}
  header {flex-wrap:wrap;padding:10px var(--layout-panel-pad);font-size:var(--text-control);}
  strong {margin-right:auto;}
  input {padding:7px 10px;border:1px solid var(--line);border-radius:var(--radius-control);font:inherit;
    width:min(216px,100%);color:var(--text);background:var(--color-input-bg);}
  textarea.log {resize:vertical;display:block;width:100%;margin:0;border:0;border-top:1px solid var(--line);color:var(--muted);font:var(--text-sm)/1.75 var(--font-mono);padding-block:12px;max-height:clamp(200px,37vh,450px);min-height:110px;user-select:text;background:var(--color-input-bg);
    padding-inline:var(--layout-panel-pad);border-radius:0 0 var(--radius-card) var(--radius-card);}
  p {color:var(--warn);padding:var(--space-4);}
</style>
