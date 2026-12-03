<script lang="ts">
  import { api, errText } from '../lib/api'
  import type { Settings, State } from '../lib/types'

  export let capabilities: readonly string[]
  export let state: State
  export let onRefresh: () => Promise<void>

  let draft: Settings = { ...state.config }
  let message = ''
  let busy = false

  // 外部快照刷新时，若用户没有正在编辑的差异就跟随更新。
  let touched = false
  $: if (!touched) draft = { ...state.config }

  function edit<K extends keyof Settings>(key: K, value: Settings[K]) {
    touched = true
    draft = { ...draft, [key]: value }
  }

  async function save() {
    if (busy) return
    busy = true
    try {
      message = await api.saveSettings(draft)
      touched = false
      await onRefresh()
    } catch (e) {
      message = errText(e)
    } finally {
      busy = false
    }
  }

  async function open(which: string) {
    try {
      message = await api.openFolder(which)
    } catch (e) {
      message = errText(e)
    }
  }
</script>

<header class="head">
  <div>
    <h2>当前游戏设置</h2>
    <p class="muted sub">所有路径都会被校验；填错时保存会被拒绝并说明原因。</p>
  </div>
  <div class="actions">
    <button class="primary" on:click={save} disabled={busy}>保存</button>
  </div>
</header>

{#if message}<div class="banner">{message}</div>{/if}

<section class="panel">
  <div class="panel-title">路径</div>
  <div class="body">
    <label class="field">
      <span>客户端目录</span>
      <div class="inline">
        <input class="mono" type="text" value={draft.gamePath} on:input={(e) => edit('gamePath', e.currentTarget.value)} />
        <button class="quiet" on:click={() => open('game')}>打开</button>
      </div>
    </label>

    {#if capabilities.includes('external-server')}
    <label class="field">
      <span>服务端目录</span>
      <div class="inline">
        <input class="mono" type="text" value={draft.serverPath} on:input={(e) => edit('serverPath', e.currentTarget.value)} />
        <button class="quiet" on:click={() => open('server')}>打开</button>
      </div>
    </label>

    {/if}
    {#if capabilities.includes('network-hook')}
    <label class="field">
      <span>根证书目录</span>
      <div class="inline">
        <input class="mono" type="text" value={draft.caPath} on:input={(e) => edit('caPath', e.currentTarget.value)} />
        <button class="quiet" on:click={() => open('ca')}>打开</button>
      </div>
    </label>

    <label class="field">
      <span>注入 DLL</span>
      <input class="mono" type="text" value={draft.hookDLL} on:input={(e) => edit('hookDLL', e.currentTarget.value)} />
    </label>

    {/if}
    {#if capabilities.includes('mod-injection')}
    <label class="field">
      <span>SRMI 目录</span>
      <div class="inline">
        <input class="mono" type="text" value={draft.srmiDir} on:input={(e) => edit('srmiDir', e.currentTarget.value)} />
        <button class="quiet" on:click={() => open('srmi')}>打开</button>
      </div>
    </label>
    {/if}
  </div>
</section>

{#if capabilities.includes('external-server') || capabilities.includes('network-hook')}
<section class="panel">
  <div class="panel-title">端口</div>
  <div class="body">
    <div class="triple">
      {#if capabilities.includes('external-server')}
      <label class="field">
        <span>dispatch / gateway</span>
        <input class="mono" type="number" min="0" max="65535" value={draft.httpPort} on:input={(e) => edit('httpPort', Number(e.currentTarget.value))} />
      </label>
      <label class="field">
        <span>游戏 UDP</span>
        <input class="mono" type="number" min="0" max="65535" value={draft.gamePort} on:input={(e) => edit('gamePort', Number(e.currentTarget.value))} />
      </label>
      {/if}
      {#if capabilities.includes('network-hook')}
      <label class="field">
        <span>本地代理（0 = 随机）</span>
        <input class="mono" type="number" min="0" max="65535" value={draft.proxyPort} on:input={(e) => edit('proxyPort', Number(e.currentTarget.value))} />
      </label>
      {/if}
    </div>
    <p class="hint">端口必须与服务端 Config.json 一致，否则启动会挂到超时——启动前的闸门会先拦下并给出正确值。</p>
  </div>
</section>

{/if}
{#if capabilities.includes('mod-injection')}
<section class="panel">
  <div class="panel-title">模型注入</div>
  <div class="body">
    <label class="switch">
      <input type="checkbox" checked={draft.enableMods} on:change={(e) => edit('enableMods', e.currentTarget.checked)} />
      <span>启动时一并注入 SRMI 的 d3d11.dll</span>
    </label>
    <p class="hint">
      默认关闭：模型注入会拖慢启动，3DMigoto 出问题时的日志噪声也更大。
      开启前 SRMI 目录必须可用。当前目录下 {state.chain.modCount} 个 mod。
    </p>
  </div>
</section>

{/if}

<style>
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 24px;
    margin-bottom: 24px;
  }
  h2 { font-size: 26px; font-weight: 600; }
  .sub { margin-top: 5px; font-size: 13px; }
  .actions { display: flex; gap: 10px; flex: none; }

  .banner {
    margin-bottom: 18px;
    padding: 11px 15px;
    border: 1px solid var(--line);
    background: var(--panel);
    border-radius: var(--r-sm);
    color: var(--muted);
    font-size: 13px;
    white-space: pre-wrap;
  }

  .panel { margin-bottom: 18px; }
  .body { padding: 18px; display: flex; flex-direction: column; gap: 16px; }

  .field { display: flex; flex-direction: column; gap: 7px; font-size: 12.5px; color: var(--muted); }
  .inline { display: flex; gap: 8px; }
  .inline input { flex: 1; }
  .inline button { flex: none; padding: 7px 12px; font-size: 12px; }

  .triple { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; }

  .hint { color: var(--dim); font-size: 12px; line-height: 1.7; }

  .switch { display: flex; align-items: center; gap: 10px; font-size: 13px; color: var(--text); }
  .switch input { width: 16px; height: 16px; accent-color: var(--accent); }
</style>
