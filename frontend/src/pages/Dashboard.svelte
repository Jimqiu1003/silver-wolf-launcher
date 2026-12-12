<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText } from '../lib/api'
  import type { State } from '../lib/types'
  import type { GameEntry, InstallView, ActivityView, ArtworkView } from '../lib/view'
  import { pickField } from '../lib/view'
  import { EMPTY_IMAGE, loadActivity, loadArtwork, placeholderArtwork } from '../lib/artwork'
  import { modeLabel, phaseLabel, phaseTone } from '../lib/session'
  import { launchPlan } from '../lib/launch'
  import Artwork from '../components/Artwork.svelte'
  import StateBlock from '../components/StateBlock.svelte'
  import NavIcon from '../shell/NavIcon.svelte'

  export let stale = false
  export let onLocate: (target: string) => void = () => {}
  export let state: State
  /** 当前游戏。可能为 null（还没选/读不到），此时 Hero 用更中性的占位。 */
  export let game: GameEntry | null = null
  export let onRefresh: () => Promise<void>
  /** 当前可见的路由 id（来自 nav 模型）。用于显示活动页入口。 */
  export let navIds: string[] = []
  /** 打开完整活动记录。 */
  export let onNavigate: (workspace: 'global' | 'game', id: string) => void = () => {}

  let coverTarget: 'hero' | 'card' = 'hero'
  let busy = ''
  let failed = false
  let message = ''

  let artwork: ArtworkView = placeholderArtwork('')
  let artRequest = 0
  let artworkFor = ''

  let activity: ActivityView = { state: 'unknown', value: [], message: '' }
  let activityLoading = true

  /** 封面管理默认收起：它会把 Hero 下方撑开，不该常驻。 */
  let coverOpen = false

  // ── 派生：游戏身份 ──────────────────────────────────────
  $: gameId = game?.id ?? ''
  $: gameName = game?.name ?? '尚未选择游戏'

  // installs 是 Field：探测失败与"没装"是两件事，不能都渲染成"未安装"
  $: installsField = pickField<InstallView[]>(game?.installs, [])
  $: installs = installsField.state === 'ok' ? installsField.value : []
  $: primary = installs.find(i => i.valid)
  $: unknownInstall = installsField.state === 'error' || installsField.state === 'unknown'
  $: version = primary?.version.state === 'ok' ? primary.version.value : ''
  $: versionLabel = version ? '版本 ' + version : '版本未知'
  $: hsr = gameId === 'hsr'
  $: supportsPrivate = hsr && !!game?.capabilities.includes('private-server')
  $: supportsServer = hsr && !!game?.capabilities.includes('external-server')

  // ── 派生：素材 ─────────────────────────────────────────
  // 只认属于当前游戏的结果：切游戏时旧请求可能后返回
  $: heroField =
    gameId && artwork.GameID === gameId
      ? artwork.Hero
      : {
          state: 'unknown' as const,
          value: EMPTY_IMAGE,
          message: gameId ? '正在读取素材' : '还没有选择游戏',
        }

  // ── 派生：会话与闸门 ───────────────────────────────────
  $: plan = launchPlan(state)
  $: connection = state.running.connection
  $: lastWithoutProxy = connection?.sampled && !connection.proxyOn && connection.confirmed
  $: sessionActive = state.running.session
  $: sessionUnknown = state.running.sessionPhase === 'unknown'
  $: actionable = plan.issues.filter(issue => issue.target === 'server'
    ? navIds.includes('server') : navIds.includes('settings') && game?.capabilities.includes('game-settings'))
  $: locked = !!busy || stale

  $: phaseText = phaseLabel(state.running.sessionPhase)
  $: modeText = modeLabel(state.running.sessionMode)
  $: tone = state.running.sessionMode === 'private' && state.running.sessionPhase !== 'failed'
    ? connection?.stage === 'confirmed' ? 'ok' : 'warn'
    : phaseTone(state.running.sessionPhase)
  $: privateLabel = state.running.game
    ? '游戏运行中'
    : sessionActive
      ? '会话进行中'
      : sessionUnknown
        ? '状态未知'
        : '启动私服'

  $: canOpenGameFolder = hsr && !!state.config?.gamePath && !!game?.capabilities.includes('game-settings')

  // ── 数据加载 ───────────────────────────────────────────
  async function refreshArtwork(id: string) {
    const request = ++artRequest
    if (!id) {
      artwork = placeholderArtwork('', '还没有选择游戏')
      artworkFor = ''
      return
    }
    artworkFor = id
    const view = await loadArtwork(id)
    // 期间换了游戏就丢弃这次结果，避免旧图盖住新游戏
    if (artworkFor !== id || request !== artRequest) return
    artwork = view
  }

  let activityRequest = 0
  async function refreshActivity() {
    const request = ++activityRequest
    const view = await loadActivity()
    if (request !== activityRequest) return
    activity = view
    activityLoading = false
  }

  onMount(() => { void refreshActivity() })

  // 切游戏即换素材（不等待、不阻塞其他内容）
  $: if (gameId !== artworkFor) {
    void refreshArtwork(gameId)
  }

  // ── 动作 ───────────────────────────────────────────────
  async function act(label: string, fn: () => Promise<string>) {
    if (busy) return
    busy = label
    failed = false
    message = '正在执行…'
    try {
      message = await fn()
    } catch (e) {
      failed = true
      message = errText(e)
    } finally {
      await onRefresh()
      busy = ''
      // 启动/停止会写一条活动记录，操作完顺手刷新
      void refreshActivity()
    }
  }

  const startPrivate = () => act('private', () => api.startPrivate())
  const startOfficial = () => act('official', () => api.startOfficial())
  const stopServer = () => act('stop', () => api.stopServer())
  const openFolder = (which: string) =>
    act(which, async () => (await api.openFolder(which)) || '已打开')

  /** 活动时间戳只留到分钟，原样字符串里带 T 分隔符不好读。 */
  function stamp(s: string): string {
    if (!s) return ''
    const t = s.replace('T', ' ')
    return t.length > 16 ? t.slice(0, 16) : t
  }

  $: portRows = [
    { label: 'HTTP', cfg: state.config.httpPort, live: state.ports.httpOpen },
    { label: 'UDP', cfg: state.config.gamePort, live: state.ports.gameOpen },
  ]
</script>

<section class="hero">
  <div class="hero-art">
    <Artwork field={heroField} name={gameName} kind="hero" gameId={gameId} />
  </div>
  <div class="hero-veil" aria-hidden="true"></div>
  <div class="hero-body">
    <p class="eyebrow">当前游戏 <span>{gameId.toUpperCase()}</span></p>
    <h1>{gameName}</h1>
    <p class="ident">
      <span class="mono">{versionLabel}</span>
      <span title={installsField.message}>{unknownInstall ? '安装状态未知' : primary ? '已安装' : '未安装'}</span>
    </p>
    {#if hsr}
      <div class="hero-actions">
        {#if supportsPrivate}
          <button class:primary={plan.gate.private} on:click={startPrivate} disabled={locked || !plan.gate.private}
            title="启动服务端、本地代理与游戏，共用官方客户端">
            {busy === 'private' ? '正在启动…' : privateLabel}
          </button>
        {/if}
        <button class:primary={!supportsPrivate || !plan.gate.private} on:click={startOfficial} disabled={locked || !plan.official}
          title="打开官方启动器，不接管网络">
          {busy === 'official' ? '正在打开…' : '官方客户端'}
        </button>
      </div>
      {#if plan.occupied}
        <p class="reason">{plan.gate.officialReason}</p>
      {:else if !supportsPrivate || !plan.gate.private}
        <p class="reason">{plan.official ? '可以独立打开官方启动器' : '请先检查下方的启动条件'}</p>
      {:else}
        {#if state.net.proxyUnknown}
          <p class="reason">无法读取系统代理状态。启动器不会更改代理设置。</p>
        {:else if state.net.proxyOn && lastWithoutProxy}
          <p class="reason">上次握手成功时系统代理关闭，当前已开启。若卡在分发阶段，请检查系统代理例外。</p>
        {:else if state.net.proxyOn}
          <p class="reason">系统代理已开启。若迟迟没有本地分发响应，请在网络诊断中核对游戏连接。</p>
        {:else}
          <p class="reason">私服会启动本地服务与代理并加载注入组件，官方模式仅打开启动器。</p>
        {/if}
      {/if}
    {/if}
  </div>
  {#if gameId}
    <button class="cover-btn" aria-expanded={coverOpen} on:click={() => (coverOpen = !coverOpen)}>
      {coverOpen ? '收起封面设置' : '更换封面'}
    </button>
  {/if}
</section>

{#if coverOpen && gameId}
  <section class="panel covers">
    <div class="actions">
      <button aria-pressed={coverTarget === 'hero'} on:click={() => coverTarget = 'hero'}>总览封面</button>
      <button aria-pressed={coverTarget === 'card'} on:click={() => coverTarget = 'card'}>游戏库卡片</button>
    </div>
    {#key coverTarget}
      <Artwork field={coverTarget === 'hero' ? heroField : artwork.Card} name={gameName}
        kind="thumb" target={coverTarget} gameId={gameId} editable on:updated={() => refreshArtwork(gameId)} />
    {/key}
  </section>
{/if}

{#if state.firstRun && hsr && game?.capabilities.includes('game-settings') && navIds.includes('settings')}
  <section class="notice">
    <strong>首次配置</strong>
    <span>已检查常用安装位置。请核对客户端、服务端和运行组件，MOD 可稍后设置。</span>
    <button class="primary" on:click={() => onLocate('paths')}>开始配置</button>
  </section>
{/if}

{#if message}
  <div role="status" class="notice" class:failed>{message}</div>
{/if}

{#if hsr}
  {#if sessionActive || sessionUnknown}
    <div class="notice" role="status">
      {#if sessionActive}
        <span class="dot" data-tone={tone}></span>
        {modeText} · {state.running.sessionMode === 'private' && state.running.sessionPhase === 'running' ? '客户端运行中' : phaseText} · PID {state.running.sessionPid}
      {/if}
      <span>{state.running.sessionMsg}</span>
      {#if connection && !connection.confirmed && navIds.includes('settings')}
        <button class="quiet" on:click={() => onLocate('diagnostics')}>查看诊断</button>
      {/if}
    </div>
  {:else if connection?.checkedAt && supportsPrivate}
    <div class="notice history" role="status">
      <span class="dot" data-tone={connection.confirmed ? 'ok' : 'warn'}></span>
      <span>上次私服 · {stamp(connection.checkedAt)} · {connection.confirmed ? '已确认本地握手' : '未确认连接'}</span>
      {#if !connection.confirmed}<span class="muted">{connection.message}</span>{/if}
      {#if navIds.includes('settings')}<button class="quiet" on:click={() => onLocate('diagnostics')}>查看诊断</button>{/if}
    </div>
  {/if}

  {#if (supportsPrivate && plan.issues.length) || plan.officialIssue}
    <section class="panel problems">
      <h2>启动前需要处理</h2>
      {#if supportsPrivate}
        {#each plan.issues as issue}
          <div class="issue">
            <span>{issue.detail}</span>
            {#if actionable.includes(issue)}
              <button on:click={() => onLocate(issue.target)}>{issue.action}</button>
            {/if}
          </div>
        {/each}
      {/if}
      {#if plan.officialIssue && (!supportsPrivate || !plan.issues.some(i => i.detail === plan.officialIssue))}
        <div class="issue">
          <span>官方客户端 · {plan.officialIssue}</span>
          {#if navIds.includes('settings') && game?.capabilities.includes('game-settings')}
            <button on:click={() => onLocate('gamePath')}>检查路径</button>
          {/if}
        </div>
      {/if}
    </section>
  {/if}
{/if}

<section class="panel environment">
  <div class="panel-title">
    <h2>环境概览</h2>
    <div class="actions">
      {#if canOpenGameFolder}
        <button class="quiet" disabled={locked} on:click={() => openFolder('game')}>打开游戏目录</button>
      {/if}
      {#if supportsServer}
        <button class="quiet" on:click={stopServer} disabled={locked || !plan.canStop}>
          {busy === 'stop' ? '正在停止…' : '停止服务端'}
        </button>
      {/if}
      <button class="quiet" disabled={!!busy} on:click={() => { void onRefresh(); void refreshActivity() }}><NavIcon name="updates" size={15}/>刷新环境</button>
    </div>
  </div>
  {#if hsr}
    <div class="grid">
      <article>
        <div class="line"><span>客户端</span><span class="tag" data-tone={state.client.ready ? 'ok' : 'warn'}>{state.client.ready ? '就绪' : '需处理'}</span></div>
        <strong>{state.client.version || '版本未知'}</strong>
        <p class="path" title={state.client.path}>{state.client.path || '路径未配置'}</p>
      </article>
      {#if supportsServer}
        <article>
          <div class="line"><span>服务端</span>
            <span class="tag" data-tone={state.compatible && !state.serverRun.mismatch && state.server.ready ? 'ok' : 'warn'}>
              {state.serverRun.mismatch ? '运行目标不一致' : !state.server.ready ? '需处理' : state.compatible ? '版本一致' : state.declared && state.client.version ? '版本不一致' : '待确认'}
            </span>
          </div>
          <strong>{state.declared || '版本未知'}</strong>
          <p class="path" title={state.server.path}>{state.server.path || '路径未配置'}</p>
        </article>
      {/if}
      <article>
        <div class="line"><span>运行状态</span><span>{sessionUnknown ? '状态未知' : state.running.game ? '游戏运行中' : sessionActive ? phaseText : state.running.server ? '服务端运行中' : '空闲'}</span></div>
        <div class="line"><span>游戏进程</span><span>{state.running.game ? 'PID ' + state.running.gamePid : '未运行'}</span></div>
        {#if supportsServer}
          <div class="line"><span>服务端进程</span><span>{state.running.server ? 'PID ' + state.running.srvPid : '未运行'}</span></div>
          {#each portRows as port}
            <div class="line"><span>{port.label} 端口</span><span>{port.cfg || '未配置'} <span class:live={port.live}>{port.live ? '监听中' : '未监听'}</span></span></div>
          {/each}
        {/if}
      </article>
    </div>
  {:else}
    <p class="notice">{primary?.root || installsField.message || '请在游戏库中重新检测游戏。'}</p>
  {/if}
</section>

<section>
  <article class="panel">
    <div class="panel-title">
      <span>最近活动</span>
      {#if navIds.includes('activity')}
        <button class="link" on:click={() => onNavigate('global', 'activity')}>查看全部</button>
      {/if}
    </div>
    <div class="body">
      {#if activityLoading}
        <StateBlock state="loading" title="正在读取活动记录" />
      {:else if activity.state === 'error' || activity.state === 'unknown'}
        <StateBlock state="error" title="读取活动记录失败" message={activity.message ?? ''} />
      {:else if activity.value.length === 0}
        <div class="empty">
          <p>还没有活动记录</p>
          {#if activity.message && !['还没有操作记录', '还没有活动记录'].includes(activity.message)}
            <p class="dim">{activity.message}</p>
          {/if}
        </div>
      {:else}
        <ol class="activity">
          {#each activity.value.slice(0, 6) as entry (entry.id)}
            <li class="activity-row">
              <span class="dot" data-tone={entry.result === 'failed' ? 'bad' : 'ok'} />
              <span class="activity-body">
                <span class="activity-detail">{entry.detail || entry.kindLabel || entry.kind}</span>
                {#if entry.detail && entry.detail !== entry.kindLabel}<span class="activity-sub">{entry.kindLabel || entry.kind}</span>{/if}
              </span>
              {#if entry.resultLabel}
                <span class="tag" data-tone={entry.result === 'failed' ? 'bad' : 'ok'}>
                  {entry.resultLabel}
                </span>
              {/if}
              <span class="activity-time mono">{stamp(entry.createdAt)}</span>
            </li>
          {/each}
        </ol>
      {/if}
    </div>
  </article>
</section>

<style>
  .hero { position: relative; overflow: hidden; isolation: isolate; border-radius: var(--radius-hero); border: 1px solid var(--line); }
  .hero-art, .hero-veil { position: absolute; inset: 0; z-index: -1; }
  .hero-veil { background: linear-gradient(90deg, var(--bg) 0%, color-mix(in srgb, var(--bg) 80%, transparent) 38%, transparent 82%); }
  .hero-body { padding: clamp(24px, 4vh, 52px) 4%; }
  .eyebrow, .ident, .reason { color: var(--muted); font-size: 13px; }
  .eyebrow { letter-spacing: .12em; }
  .eyebrow span { color: var(--color-brand-hover); margin-left: 8px; }
  h1 { font-size: clamp(28px, 3vw, 46px); margin: 6px 0; letter-spacing: .035em; }
  .ident, .hero-actions, .actions, .line, .issue, button { display: flex; align-items: center; gap: 10px; }
  .ident span + span { border-left: 1px solid var(--color-border-strong); padding-left: 12px; }
  .hero-actions { margin: 24px 0 10px; }
  .hero-actions button.primary:not(:disabled) { background: var(--color-brand-hover); border-color: var(--color-brand-hover); }
  .hero-actions button.primary:not(:disabled):hover { background: var(--text); }
  .hero-actions button { padding: 11px 26px; font-size: 15px; }
  .reason { max-width: 58%; font-size: 12px; }
  .cover-btn { position: absolute; top: 16px; right: 16px; background: var(--color-scrim); font-size: 12px; }
  .covers, .problems { display: grid; gap: 12px; padding: 16px 20px; }
  [aria-pressed=true] { background: var(--accent-soft); border-color: var(--accent); }
  .problems { border-color: var(--color-warning-border); }
  .issue, .line { justify-content: space-between; }
  .issue { font-size: 13px; overflow-wrap: anywhere; }
  .issue button { flex: none; padding: 5px 12px; }
  .problems h2 { color: var(--warn); }
  .history { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; font-size: 13px; }
  .history button { margin-left: auto; }
  .notice { padding: 12px 18px; background: var(--panel); border-radius: var(--r); overflow-wrap: anywhere; }
  .failed { color: var(--bad); }
  .panel-title { padding: 10px 18px; }
  h2, .panel-title > span { font-size: 15px; color: var(--text); font-weight: 600; }
  .actions button { padding: 5px 10px; color: var(--muted); font-size: 12px; gap: 6px; }
  .grid { display: grid; grid-template-columns: 1fr 1fr 1.18fr; padding: 18px 0; }
  .grid article { min-width: 0; padding: 0 20px; }
  .grid article + article { border-left: 1px solid var(--line); }
  strong { display: block; margin: 10px 0 4px; font: 22px var(--font-mono); }
  .path, .line { font-size: 12px; color: var(--muted); }
  .path { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; user-select: text; }
  .line:first-child { margin-bottom: 5px; font-size: 14px; color: var(--text); }
  .live { color: var(--ok); }
  .empty { padding: 14px 20px; color: var(--muted); font-size: 13px; }
  .activity { list-style: none; padding: 0 20px; margin: 0; }
  .activity-row { display: flex; gap: 14px; align-items: center; padding: 12px 0; font-size: 13px; }
  .activity-row + li { border-top: 1px solid var(--line); }
  .activity-body { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .activity-sub, .activity-time { font-size: 12px; color: var(--dim); }
  .activity-sub { display: block; }
  .link { background: none; border: none; color: var(--color-brand-hover); }
  @media (max-width: 1040px) {
    .grid article { padding: 0 12px; }
    .actions { gap: 4px; }
    .reason { max-width: 72%; }
  }
</style>
