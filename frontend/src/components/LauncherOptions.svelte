<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText, type ImporterInfo } from '../lib/api'
  import type { State } from '../lib/types'
  import { importerKey, loadPreferences, savePreferences, scales, waits, defaults, type Preferences, type SettingsSection } from '../lib/preferences'

  export let id: string
  export let title: string
  export let state: State
  export let visible = true
  export let gameSettings = false
  export let tab: SettingsSection = 'general'
  export let diagnostics: boolean
  export let suggestion = ''
  let mounted = false
  let options = loadPreferences()
  let importer: ImporterInfo | undefined
  let loading = true, error = '', notice = ''
  let disposed = false, request = 0
  $: game = options.games[id] ?? { seconds: 60, mods: 'auto' }
  $: key = importerKey(id)
  $: if ((tab === 'advanced' && !diagnostics) || (tab === 'game' && !gameSettings)) tab = 'general'
  $: if (mounted) refreshFor(id, visible)
  $: launchName = importer?.launch === 'DIRECT' ? '直接启动' : importer?.launch === 'CUSTOM' ? '自定义' : importer?.launch === 'DEFAULT' ? '默认' : '其他'
  const enabled = (v: boolean|null) => v === true ? '开启' : v === false ? '关闭' : '未设置'
  const logNames = new Map([['DISABLED','关闭'],['ERROR','错误'],['WARNING','警告'],['INFO','信息'],['DEBUG','调试']])
  const inputModes = new Map([['MODS','仅 MOD'],['ALL','全部']])

  function change(next: Preferences) {
    error = notice = ''
    try {
      savePreferences(next)
      options = next
      notice = '已保存到本机'
    } catch { error = '无法保存偏好，请检查本机存储。' }
  }
  function updateGame(patch: Partial<Preferences['games'][string]>) {
    change({...options, games:{...options.games, [id]:{...game,...patch}}})
  }
  function changeWindow(value: string) {
    if (value === 'keep' || value === 'minimise' || value === 'close') change({...options,after:value})
  }
  function changeMods(value: string) {
    if (value === 'on' || value === 'off' || value === 'auto') updateGame({mods:value})
  }
  function reset() {
    const initial = defaults()
    if (tab === 'launcher') change({...options,scale:initial.scale,contrast:initial.contrast})
    else {
      const games = {...options.games}
      delete games[id]
      change({...options,after:initial.after,games})
    }
  }
  async function check() {
    const token = ++request
    loading = true
    error = notice = suggestion = ''
    try {
      const info = await api.importerInfo(id)
      if (disposed || token !== request) return
      importer = info
      if (id === 'hsr' && info.suggested && info.matched && !info.issue) suggestion = info.root
    } catch (e) {
      if (disposed || token !== request) return
      importer = undefined
      error = errText(e)
    } finally { if (!disposed && token === request) loading = false }
  }
  async function openMods() {
    try { await api.openModFolder(id) } catch(e) { error = errText(e) }
  }
  function show(page: SettingsSection) {
    tab = page
    notice = ''
    if (page === 'importer' && !loading) void check()
  }
  // The frame can outlive a game switch while its settings draft is dirty.
  function refreshFor(game: string, active: boolean) {
    ++request
    importer = undefined
    error = notice = suggestion = ''
    if (active && game && typeof api.importerInfo === 'function') void check()
    else loading = false
  }
  onMount(() => {
    mounted = true
    return () => { disposed = true }
  })
</script>

<section class="split-pane" aria-labelledby="application-settings">
  <div class="rail split-rail">
    <h2 id="application-settings">应用设置</h2>
    <nav class="rail-items" aria-label="设置分组">
      <button aria-pressed={tab==='general'} on:click={()=>show('general')}>通用</button>
      <button aria-pressed={tab==='launcher'} on:click={()=>show('launcher')}>启动器</button>
      <button aria-pressed={tab==='importer'} on:click={()=>show('importer')}>{key}</button>
      {#if gameSettings}
        <button aria-pressed={tab==='game'} on:click={()=>show('game')}>路径与端口</button>
      {/if}
      {#if diagnostics}
        <button id="diagnostics" aria-pressed={tab==='advanced'} on:click={()=>show('advanced')}>高级 · 诊断</button>
      {/if}
    </nav>
  </div>
  <div class="body">
    <div hidden={!visible || tab !== 'game' || !gameSettings}><slot /></div>
    {#if visible && tab === 'advanced' && diagnostics}
      <h3>连接与诊断</h3>
      <div class="row">
        <div><b>系统代理</b><p>银狼保留 Windows 代理设置，本机服务使用回环地址。</p></div>
        <span>{state.net?.proxyUnknown || !state.net ? '未知' : state.net.proxyOn ? '已开启' : '未开启'}</span>
      </div>
      <div class="row">
        <div><b>隧道网卡</b><p>检测 TUN 等虚拟网卡。是否经过代理，需结合具体连接判断。</p></div>
        <span>{state.net?.tunnelUp === true ? '已检测到' : state.net?.tunnelUp === false ? '未检测到' : '未读取'}</span>
      </div>
      <div class="row">
        <div><b>更新与下载</b><p>游戏启动不检查新版本。服务端更新从各游戏的服务端页手动发起。</p></div>
        <span>手动</span>
      </div>
      <div class="row">
        <div><b>XXMI 扩展命令</b><p>仅显示所选预设的配置状态，命令内容由 XXMI 管理。</p></div>
        <span>{importer?.root ? '启动前 '+(importer.pre?'开':'关')+' · 加载后 '+(importer.post?'开':'关') : '未读取'}</span>
      </div>
      <div class="diagnostics"><slot name="diagnostics" /></div>
    {:else if tab === 'importer'}
      <header><h3>{title} · {key}</h3><button class="quiet" disabled={loading} on:click={check}>{loading?'读取中…':'重新检查'}</button></header>
      {#if importer}
        <div class="state" class:warning={!!importer.issue}>
          <span class="dot" data-tone={importer.issue?'warn':'ok'}></span>
          <span>{importer.issue || (importer.matched ? '已核对客户端目录' : '未验证路径')}</span>
        </div>
        {#if importer.suggested && suggestion}
          <p>检测到匹配的 SRMI。可在「路径与端口」中采用并保存，银狼不会自动开启 MOD。</p>
        {/if}
        {#each [['银狼客户端',importer.client],['XXMI 客户端',importer.gameFolder],[key+' 目录',importer.root],['MOD 目录',importer.mods]] as field}
          <div class="path"><b>{field[0]}</b><span class="mono">{field[1] || '未设置'}</span></div>
        {/each}
        <div class="row">
          <span class="modes">{importer.version ? key+' '+importer.version+' · ' : ''}{importer.root ? launchName : '未读取'}{importer.timeout>0 ? ' · XXMI 等待 '+importer.timeout+' 秒' : ''}</span>
          <button disabled={loading || !importer.canManage} on:click={openMods}>打开 MOD 目录</button>
        </div>
        {#if importer.display}
          {@const opts = importer.display}
          <details>
            <summary>输入与日志<span>{key} 预设 · 只读</span></summary>
            <dl>
              <div><dt>默认启用输入</dt><dd>{enabled(opts.input)}</dd></div>
              <div><dt>输入禁用范围</dt><dd>{inputModes.get(opts.input_disable_mode) ?? '未知'}</dd></div>
              <div><dt>静音警告</dt><dd>{enabled(opts.mute_warnings)}</dd></div>
              <div><dt>日志级别</dt><dd>{logNames.get(opts.log_level) ?? '未知'}</dd></div>
              <div><dt>管理组件配置</dt><dd>{enabled(opts.manage_xxmi_dll_config)}</dd></div>
              <div><dt>清除未知 MOD 设置</dt><dd>{enabled(opts.clear_unknown_settings)}</dd></div>
            </dl>
          </details>
        {/if}
        <p>在 XXMI 中修改组件配置后，点击「重新检查」读取最新设置。</p>
      {/if}
    {:else if tab === 'general' || tab === 'launcher'}
      <header><h3>{tab==='general'?'启动行为':'外观与权限'}</h3><button class="quiet" on:click={reset}>恢复本组默认</button></header>
      {#if tab === 'general'}
        <div class="row">
          <div><b>游戏启动后</b><p>检测到客户端进程后再操作银狼窗口。</p></div>
          <select aria-label="游戏启动后" value={options.after} on:change={event=>changeWindow(event.currentTarget.value)}>
            <option value="keep">保留窗口</option><option value="minimise">最小化</option><option value="close">关闭启动器</option>
          </select>
        </div>
        <h3 class="sub">{gameSettings ? '当前游戏设置' : title + ' · 启动设置'}</h3>
        {#if id!=='hsr'}
          <div class="row">
            <div><b>客户端等待时间</b><p>从发出启动请求算起，不影响本机服务启动。</p></div>
            <select aria-label="客户端等待时间" value={game.seconds} on:change={e=>updateGame({seconds:Number(e.currentTarget.value)})}>
              {#each waits as seconds}<option value={seconds}>{seconds} 秒</option>{/each}
            </select>
          </div>
          <div class="row">
            <div><b>默认使用 MOD</b><p>{id==='genshin'?'此版本使用已验证的 GIMI 私服预设。':'进入总览时使用此选择，启动前仍可调整。'}</p></div>
            {#if id==='genshin'}<span>通过 GIMI 启动</span>
            {:else}
              <select aria-label="默认使用 MOD" value={game.mods} on:change={e=>changeMods(e.currentTarget.value)}>
                <option value="auto">{id==='zzz'?'预设就绪时启用':'跟随默认（关）'}</option><option value="on">启用 {key}</option><option value="off">停用</option>
              </select>
            {/if}
          </div>
        {:else}
          <div class="row"><div><b>模型 MOD</b><p>SRMI {state.config.enableMods?'已启用':'已停用'}。客户端目录、端口和 SRMI 设置随游戏保存。</p></div>
            {#if gameSettings}<button on:click={()=>show('game')}>编辑游戏设置</button>{/if}
          </div>
        {/if}
      {:else}
        <div class="row">
          <div><b>界面缩放</b><p>100% 跟随系统显示比例。</p></div>
          <select aria-label="界面缩放" value={options.scale} on:change={e=>change({...options,scale:Number(e.currentTarget.value)})}>
            {#each scales as scale}<option value={scale}>{scale}%</option>{/each}
          </select>
        </div>
        <div class="row">
          <div><b>界面主题</b><p>增强对比度可提高文字和分隔线的可见度。</p></div>
          <select aria-label="界面主题" value={options.contrast?'high':'default'} on:change={e=>change({...options,contrast:e.currentTarget.value==='high'})}>
            <option value="default">银狼深色</option><option value="high">高对比深色</option>
          </select>
        </div>
        <div class="row"><div><b>启动权限</b><p>桌面版默认请求管理员权限，安装器使用当前用户权限。</p></div>
          <span>{importer ? (importer.elevated?'管理员':'普通用户') : '未读取'}</span>
        </div>
      {/if}
    {/if}
    {#if error && tab!=='game'}<p class="problem" role="alert">{error}</p>{:else if notice}<p class="saved" role="status">{notice}</p>{/if}
  </div>
</section>

<style>
  .diagnostics { container: diagnostics / inline-size; display: grid; gap: var(--layout-card-gap); margin-top: var(--space-3); min-width: 0; grid-template-columns: minmax(0,1fr); }
  .diagnostics:empty { display: none; }
  @container workspace (width > 740px) { nav { position: sticky; top: 0; } }
  .rail h2 {
    font-size: var(--text-control);
    font-weight: var(--weight-medium);
    color: var(--color-text-muted);
    padding: var(--space-2) var(--space-3) var(--space-3);
  }
  .body { min-width: 0; padding: 14px var(--space-6) var(--space-4); }
  h3 { font-size: var(--text-md); font-weight: var(--weight-semibold); }
  header,.row { display: flex; justify-content: space-between; align-items: center; gap: 16px; }
  header { min-height: 40px; }
  .sub { margin: 16px 0 2px; }
  .row { padding: 14px 0; }
  .row + .row,.path + .path,.path + .row { border-top: 1px solid var(--color-border); }
  b { font-weight: var(--weight-medium); }
  .row > span:not(.modes), button { flex: none; }
  .row > span { color: var(--color-text-secondary); font-size: var(--text-sm); }
  p, .path { color: var(--color-text-secondary); font-size: var(--text-sm); overflow-wrap: anywhere; }
  p { margin-top: 4px; }
  .body button, select { min-height: var(--control-height); font-size: var(--text-control); }
  select { width: 155px; padding: 8px; background: var(--color-surface); border: 1px solid var(--color-border-strong); border-radius: var(--radius-control); font-family: inherit; color: inherit; flex-shrink: 0; }
  select:focus-visible { outline: 2px solid var(--color-brand); }
  .state { color: var(--color-success); display: flex; align-items: center; gap: 8px; margin: 10px 0; font-size: var(--text-sm); }
  .dot { flex: none; }
  .warning { color: var(--color-warning); }
  .path { display: grid; grid-template-columns: 112px minmax(0,1fr); gap: 12px; padding: 12px 0; }
  .path b { color: var(--color-text); }
  details { border-block: 1px solid var(--color-border); margin-bottom: 12px; font-size: var(--text-sm); }
  summary { padding: 14px 0; cursor: pointer; font-weight: var(--weight-medium); }
  summary span { color: var(--color-text-secondary); margin-left: 12px; }
  dl { margin: 0 0 14px; display: grid; gap: 0 24px; grid-template-columns: repeat(auto-fit,minmax(min(100%,220px),1fr)); }
  dl div { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 9px 0; }
  dt { color: var(--color-text-secondary); }
  dd { margin: 0; }
  .path span { user-select: text; }
  .problem { color: var(--color-danger); }
  .saved { color: var(--color-success); }
  @container workspace (max-width: 740px) {
    .rail h2 { position: absolute; clip-path: inset(50%); width: 1px; height: 1px; padding: 0; overflow: hidden; }
    nav { flex-wrap: wrap; }
    .body { padding: 12px var(--layout-panel-pad); }
    .row,header { flex-wrap: wrap; gap:8px; }
    .path { grid-template-columns: 100px minmax(0,1fr); gap: 8px; }
  }
  @container workspace (max-width: 500px) { .path { grid-template-columns: 1fr; gap: 2px; } }
</style>
