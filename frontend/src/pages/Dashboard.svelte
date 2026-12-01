<script lang="ts">
  import { onMount, onDestroy } from 'svelte'
  import { api, errText } from '../lib/api'
  import type { State } from '../lib/types'
  import type { GameEntry, InstallView, ActivityView, ArtworkView } from '../lib/view'
  import { pickField } from '../lib/view'
  import { EMPTY_IMAGE, loadActivity, loadArtwork, placeholderArtwork } from '../lib/artwork'
  import { modeLabel, phaseLabel, phaseTone, startGate } from '../lib/session'
  import Artwork from '../components/Artwork.svelte'
  import StateBlock from '../components/StateBlock.svelte'

  // 总览（P3）。
  //
  // 替代 P2 复用的 Home.svelte。Home 保留为回归参照，不删。
  // 这一页是唯一「一屏之内决定要不要启动」的地方，因此顺序是：
  //   身份（我在看哪个游戏）→ 启动中心（我要做什么）→ 环境（做得了吗）
  //   → 快捷操作与外观 → 最近活动 → 会话日志
  //
  // Home.svelte 的每一项都在这里（对照见交付报告）：
  //   启动/停止、会话状态条、阻塞项、操作结果、客户端/服务端/运行三块、
  //   会话日志轮询。新增的是素材 Hero、游戏身份、快捷操作与最近活动。
  //
  // 所有素材/活动调用都会降级（见 lib/artwork.ts）：后端没合完时这一页
  // 仍然完整可用，只是素材位显示占位块、活动区显示"服务尚未就绪"。

  export let state: State
  /** 当前游戏。可能为 null（还没选/读不到），此时 Hero 用更中性的占位。 */
  export let game: GameEntry | null = null
  export let onRefresh: () => Promise<void>

  let busy = ''
  let message = ''

  let log = ''
  let timer: ReturnType<typeof setInterval> | null = null

  let artwork: ArtworkView = placeholderArtwork('')
  let artworkFor = ''

  let activity: ActivityView = { state: 'unknown', value: [], message: '' }
  let activityLoading = true

  // ── 派生：游戏身份 ──────────────────────────────────────
  $: gameId = game?.id ?? ''
  $: gameName = game?.name ?? '尚未选择游戏'

  // installs 是 Field：探测失败与"没装"是两件事，不能都渲染成"未安装"
  $: installsField = pickField<InstallView[]>(game?.installs, [])
  $: installs = installsField.state === 'ok' ? installsField.value : []
  $: installed = installs.some((i) => i.valid !== false)
  $: primary = installs[0] ?? null
  $: versionField = primary ? pickField<string>(primary.version, '') : null
  // 版本读不到时必须说"版本未知"，不能是空字符串（验收 F3）
  $: versionText = versionField?.state === 'ok' && versionField.value ? versionField.value : '版本未知'
  // "版本未知"已经是完整短语，不要再拼一次"版本"
  $: versionLabel = versionText === '版本未知' ? versionText : `版本 ${versionText}`
  $: installNote = primary
    ? versionField?.state === 'ok'
      ? ''
      : (versionField?.message ?? '')
    : installsField.state === 'ok'
      ? '未检测到安装'
      : (installsField.message ?? '未检测到安装')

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
  $: blockers = [
    state.ports.mismatch ? state.ports.mismatchMsg : '',
    !state.chain.ready ? state.chain.problem : '',
    !state.compatible ? `客户端与服务端版本不一致：${state.compatMsg}` : '',
  ].filter(Boolean)

  $: sessionActive = state.running.session
  $: sessionUnknown = state.running.sessionPhase === 'unknown'
  $: gate = startGate({
    session: sessionActive,
    sessionPhase: state.running.sessionPhase,
    game: state.running.game,
    blockers,
  })
  // 与 Home 一致：游戏在跑时不允许停服务端（那个进程由游戏会话管理）
  $: canStopServer = !!state.running.server && !state.running.game

  $: phaseText = phaseLabel(state.running.sessionPhase)
  $: modeText = modeLabel(state.running.sessionMode)
  $: tone = phaseTone(state.running.sessionPhase)
  $: privateLabel = state.running.game
    ? '游戏运行中'
    : sessionActive
      ? '会话进行中'
      : sessionUnknown
        ? '状态未知'
        : '启动私服'

  // ── 数据加载 ───────────────────────────────────────────
  async function refreshArtwork(id: string) {
    if (!id) {
      artwork = placeholderArtwork('', '还没有选择游戏')
      artworkFor = ''
      return
    }
    artworkFor = id
    const view = await loadArtwork(id)
    // 期间换了游戏就丢弃这次结果，避免旧图盖住新游戏
    if (artworkFor !== id) return
    artwork = view
  }

  async function refreshActivity() {
    const view = await loadActivity()
    activity = view
    activityLoading = false
  }

  async function loadLog() {
    try {
      log = await api.sessionLog(160)
    } catch {
      log = ''
    }
  }

  onMount(() => {
    loadLog()
    timer = setInterval(loadLog, 1500)
    refreshActivity()
  })
  onDestroy(() => {
    if (timer) clearInterval(timer)
  })

  // 切游戏即换素材（不等待、不阻塞其他内容）
  $: if (gameId !== artworkFor) {
    void refreshArtwork(gameId)
  }

  // ── 动作 ───────────────────────────────────────────────
  async function act(label: string, fn: () => Promise<string>) {
    if (busy) return
    busy = label
    message = '正在执行…'
    try {
      message = await fn()
    } catch (e) {
      message = errText(e)
    } finally {
      busy = ''
      await onRefresh()
      // 启动/停止会写一条活动记录，操作完顺手刷新
      void refreshActivity()
    }
  }

  const startPrivate = () => act('private', () => api.startPrivate())
  const startOfficial = () => act('official', () => api.startOfficial())
  const stopServer = () => act('stop', () => api.stopServer())
  const openFolder = (which: string) =>
    act(which, async () => (await api.openFolder(which)) || '已打开')

  async function checkUpdate() {
    await act('update', async () => {
      const st = await api.checkUpdate()
      if (st.error) return `检查失败：${st.error}`
      if (st.available) return `发现新版本 ${st.latest}（当前 ${st.current}）`
      if (st.latest) return `已是最新（上游 ${st.latest}，本地 ${st.current}）`
      return '已检查：上游没有返回版本号'
    })
  }

  /** 活动时间戳只留到分钟，原样字符串里带 T 分隔符不好读。 */
  function stamp(s: string): string {
    if (!s) return ''
    const t = s.replace('T', ' ')
    return t.length > 16 ? t.slice(0, 16) : t
  }
</script>

<section class="hero">
  <div class="hero-art">
    <Artwork field={heroField} name={gameName} kind="hero" gameId={gameId} />
  </div>
  <div class="hero-veil" aria-hidden="true"></div>

  <div class="hero-body">
    <p class="eyebrow">当前游戏</p>
    <h1>{gameName}</h1>

    <p class="ident">
      {#if gameId}<span class="mono id">{gameId}</span>{/if}
      <span class="mono">{versionLabel}</span>
      <span class="tag" data-tone={installed ? 'ok' : 'warn'}>
        {installed ? '已安装' : '未安装'}
      </span>
      {#if installNote}<span class="dim note">{installNote}</span>{/if}
    </p>

    <div class="hero-actions">
      <button
        class="primary"
        on:click={startPrivate}
        disabled={!!busy || !gate.private}
      >
        {busy === 'private' ? '正在启动…' : privateLabel}
      </button>
      <button on:click={startOfficial} disabled={!!busy || !gate.official}>
        {busy === 'official' ? '正在启动…' : '官方客户端'}
      </button>
      <button class="quiet" on:click={stopServer} disabled={!!busy || !canStopServer}>
        {busy === 'stop' ? '正在停止…' : '停止服务端'}
      </button>
    </div>

    {#if !gate.private && gate.privateReason}
      <p class="reason">{gate.privateReason}</p>
    {/if}
  </div>
</section>

{#if sessionActive}
  <div class="session-bar">
    <span class="dot" data-tone={tone} />
    <span class="session-mode">{modeText}</span>
    <span class="session-phase">{phaseText}</span>
    {#if state.running.sessionMsg}<span class="session-msg">{state.running.sessionMsg}</span>{/if}
    <span class="session-pid mono">PID {state.running.sessionPid}</span>
  </div>
{/if}

<p class="modes">
  <span><b>官方客户端</b> 只打开官方启动器，不注入、不改代理、不装证书。</span>
  <span><b>私服</b> 起服务端 + 本地代理 + 注入，共用同一份客户端。两者互斥。</span>
</p>

{#if blockers.length}
  <div class="banner">
    <strong>启动前需要处理</strong>
    {#each blockers as b}<p>{b}</p>{/each}
  </div>
{/if}

{#if message}
  <div class="banner quiet-banner">{message}</div>
{/if}

<section class="grid">
  <div class="panel">
    <div class="panel-title">
      客户端
      <span class="tag" data-tone={state.client.ready ? 'ok' : 'warn'}>
        {state.client.ready ? '就绪' : '需处理'}
      </span>
    </div>
    <div class="body">
      <div class="big mono">{state.client.version || '版本未知'}</div>
      <div class="path mono" title={state.client.path}>{state.client.path || '路径未配置'}</div>
    </div>
  </div>

  <div class="panel">
    <div class="panel-title">
      服务端
      <span class="tag" data-tone={state.compatible ? 'ok' : 'bad'}>
        {state.compatible ? '版本一致' : '版本不一致'}
      </span>
    </div>
    <div class="body">
      <div class="big mono">{state.declared || '版本未知'}</div>
      <div class="path mono" title={state.server.path}>{state.server.path || '路径未配置'}</div>
    </div>
  </div>

  <div class="panel">
    <div class="panel-title">运行状态</div>
    <div class="body rows">
      <div class="row">
        <span class="muted">游戏</span>
        <span class="mono">{state.running.game ? `PID ${state.running.gamePid}` : '未运行'}</span>
      </div>
      <div class="row">
        <span class="muted">服务端</span>
        <span class="mono">{state.running.server ? `PID ${state.running.srvPid}` : '未运行'}</span>
      </div>
      <div class="row">
        <span class="muted">端口</span>
        <span class="mono">
          {state.ports.httpPort ? `TCP ${state.ports.httpPort}` : 'TCP 未配置'} /
          {state.ports.gamePort ? `UDP ${state.ports.gamePort}` : 'UDP 未配置'}
        </span>
      </div>
    </div>
  </div>
</section>

<section class="two-col">
  <div class="panel">
    <div class="panel-title">快捷操作</div>
    <div class="body quick">
      <button class="quiet" on:click={() => openFolder('game')} disabled={!!busy}>
        打开游戏目录
      </button>
      <button class="quiet" on:click={() => openFolder('logs')} disabled={!!busy}>
        打开日志目录
      </button>
      <button class="quiet" on:click={checkUpdate} disabled={!!busy}>
        {busy === 'update' ? '检查中…' : '检查更新'}
      </button>
      <p class="hint">
        目录打不开时说明该路径还没在设置里配置；检查更新只比对上游版本，不会自动下载。
      </p>
    </div>
  </div>

  <div class="panel">
    <div class="panel-title">素材</div>
    <div class="body art-body">
      <Artwork
        field={heroField}
        name={gameName}
        kind="thumb"
        gameId={gameId}
        editable={!!gameId}
        on:updated={() => refreshArtwork(gameId)}
      />
      <p class="hint">素材用于总览的大图与游戏库卡片；内置图由程序生成，不随包分发第三方美术。</p>
    </div>
  </div>
</section>

<section class="panel">
  <div class="panel-title">
    最近活动
    <span class="dim">最近 8 条</span>
  </div>
  <div class="body">
    {#if activityLoading}
      <StateBlock state="loading" title="正在读取活动记录" />
    {:else if activity.state === 'error'}
      <StateBlock state="error" title="读取活动记录失败" message={activity.message ?? ''} />
    {:else if activity.value.length === 0}
      <StateBlock
        state="empty"
        title="还没有活动记录"
        message={activity.message || '启动一次游戏或检查更新后，这里会按时间记录每一步。'}
      />
    {:else}
      <ol class="activity">
        {#each activity.value.slice(0, 8) as entry (entry.ID)}
          <li class="activity-row">
            <span class="dot" data-tone={entry.Result === 'failed' ? 'bad' : 'ok'} />
            <span class="activity-kind">{entry.KindLabel || entry.Kind}</span>
            <span class="activity-detail">{entry.Detail}</span>
            {#if entry.ResultLabel}
              <span class="tag" data-tone={entry.Result === 'failed' ? 'bad' : 'ok'}>
                {entry.ResultLabel}
              </span>
            {/if}
            <span class="activity-time mono">{stamp(entry.CreatedAt)}</span>
          </li>
        {/each}
      </ol>
    {/if}
  </div>
</section>

<section class="panel log-panel">
  <div class="panel-title">
    会话日志
    <span class="dim mono">%AppData%\SilverWolfLauncher\logs</span>
  </div>
  <pre class="log">{log || '暂无会话日志。启动一次私服后这里会出现完整记录。'}</pre>
</section>

<style>
  /* ── Hero ───────────────────────────────────────────────
     大图 + 渐变遮罩。遮罩不是装饰：它让白字在任何素材上都可读，
     属于设计系统允许的例外（"Hero 上的可读性遮罩不算渐变堆砌"）。 */
  .hero {
    position: relative;
    display: flex;
    align-items: flex-end;
    min-height: 320px;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-hero);
    overflow: hidden;
    background: var(--color-base-bg);
  }

  .hero-art {
    position: absolute;
    inset: 0;
  }

  .hero-veil {
    position: absolute;
    inset: 0;
    background: linear-gradient(
      to top,
      var(--color-app-bg) 6%,
      var(--color-scrim) 54%,
      transparent 100%
    );
  }

  .hero-body {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    width: 100%;
    padding: var(--space-8);
  }

  .eyebrow {
    font-size: var(--text-xs);
    letter-spacing: 0.14em;
    color: var(--color-text-secondary);
  }

  h1 {
    font-size: var(--text-hero);
    font-weight: var(--weight-semibold);
    line-height: var(--leading-tight);
    letter-spacing: 0.01em;
  }

  .ident {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-3);
    font-size: var(--text-base);
    color: var(--color-text-secondary);
  }
  .ident .tag { height: 20px; }
  .note { font-size: var(--text-xs); }

  .hero-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-top: var(--space-2);
  }

  .reason {
    font-size: var(--text-sm);
    color: var(--color-warning);
  }

  /* ── 会话条 / 提示条 ──────────────────────────────────── */
  .session-bar {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-3) var(--space-4);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-card);
    background: var(--color-base-bg);
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
  }
  .session-mode { color: var(--color-text); font-weight: var(--weight-medium); }
  .session-phase { color: var(--color-brand); }
  .session-msg { color: var(--color-text-muted); }
  .session-pid { margin-left: auto; color: var(--color-text-muted); font-size: var(--text-xs); }

  /* 两种模式的互斥说明：放在操作下面一行，不用卡片也不抢视觉重心 */
  .modes {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-6);
    font-size: var(--text-sm);
    color: var(--color-text-muted);
  }
  .modes b { color: var(--color-text-secondary); font-weight: var(--weight-medium); margin-right: var(--space-1); }

  .banner {
    padding: var(--space-3) var(--space-4);
    border: 1px solid var(--color-warning-border);
    border-radius: var(--radius-card);
    background: var(--color-warning-soft);
    color: var(--color-warning);
    font-size: var(--text-sm);
  }  .banner p {
    margin-top: var(--space-1);
    color: var(--color-warning);
    white-space: pre-wrap;
  }
  .banner.quiet-banner {
    border-color: var(--color-border);
    background: var(--color-base-bg);
    color: var(--color-text-secondary);
    white-space: pre-wrap;
  }

  /* ── 环境概览 ─────────────────────────────────────────── */
  .grid {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--layout-card-gap);
  }

  .body { padding: var(--space-4); }
  .big { font-size: var(--text-xl); letter-spacing: 0.01em; }
  .path {
    margin-top: var(--space-2);
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .rows { display: flex; flex-direction: column; gap: var(--space-2); font-size: var(--text-base); }
  .row { display: flex; justify-content: space-between; gap: var(--space-3); }

  /* ── 快捷操作 + 素材 ─────────────────────────────────── */
  .two-col {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: var(--layout-card-gap);
    align-items: start;
  }

  .quick { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: flex-start; }
  .hint {
    flex: 1 1 100%;
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    line-height: var(--leading-normal);
  }

  /* 素材面板：预览高度由组件自己固定，这里只排纵向间距 */
  .art-body { display: flex; flex-direction: column; gap: var(--space-3); }

  /* ── 最近活动 ─────────────────────────────────────────── */
  .activity { display: flex; flex-direction: column; margin: 0; padding: 0; list-style: none; }

  .activity-row {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-2) 0;
    border-bottom: 1px solid var(--color-border);
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
  }
  .activity-row:last-child { border-bottom: none; }
  .activity-row:first-child { padding-top: 0; }

  .activity-kind { color: var(--color-text); white-space: nowrap; }
  .activity-detail {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--color-text-secondary);
  }
  .activity-time { color: var(--color-text-muted); font-size: var(--text-xs); white-space: nowrap; }

  /* ── 会话日志 ─────────────────────────────────────────── */
  .log-panel { display: flex; flex-direction: column; min-height: 0; }
  pre.log { max-height: calc(100vh - 560px); min-height: 160px; }

  /* 窄屏：三列改两列，两栏改单列，Hero 收紧 */
  @media (max-width: 1180px) {
    .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .two-col { grid-template-columns: minmax(0, 1fr); }
    .hero-body { padding: var(--space-6); }
    h1 { font-size: var(--text-2xl); }
  }

  @media (max-width: 900px) {
    .grid { grid-template-columns: minmax(0, 1fr); }
  }

  @media (prefers-reduced-motion: reduce) {
    .hero-actions button { transition: none; }
  }
</style>

