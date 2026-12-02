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
  import NavIcon from '../shell/NavIcon.svelte'

  // 总览（P3 建立，0.9.5 Dashboard 精修）。
  //
  // 替代 P2 复用的 Home.svelte。Home 保留为回归参照，不删。
  // 这一页是唯一「一屏之内决定要不要启动」的地方，因此顺序是：
  //   身份（我在看哪个游戏）→ 启动中心（我要做什么）→ 环境（做得了吗）
  //   → 快捷操作 与 最近活动 → 会话日志
  //
  // 精修（本次）改的是视觉与信息层次，不动业务逻辑：
  //   · Hero 从"文字压在图下方"改为"左侧文字 + 右侧主视觉"，并给左侧加强可读性遮罩；
  //     任务书 §4.1 要求人物主体不被标题或按钮遮挡，遮罩方向必须跟着文字走。
  //   · 模式说明从一行灰字改为两个紧凑说明块（§5）。
  //   · 快捷操作改为真实高频入口，按后端声明的能力过滤（§7：不支持的不显示）。
  //   · 移除与 Hero 重复的素材预览卡（§8），素材管理收到 Hero 的「更换封面」入口里。
  //   · 环境概览三卡统一结构，运行状态区分「配置端口」与「实际监听」（§6）。
  //
  // 所有素材/活动调用都会降级（见 lib/artwork.ts）：后端没合完时这一页
  // 仍然完整可用，只是素材位显示占位块、活动区显示"服务尚未就绪"。

  export let state: State
  /** 当前游戏。可能为 null（还没选/读不到），此时 Hero 用更中性的占位。 */
  export let game: GameEntry | null = null
  export let onRefresh: () => Promise<void>
  /** 当前可见的路由 id（来自 nav 模型）。快捷入口据此过滤，不显示做不到的事。 */
  export let navIds: string[] = []
  /** 切页。由 App.svelte 传入，快捷入口用。 */
  export let onNavigate: (workspace: 'global' | 'game', id: string) => void = () => {}

  let busy = ''
  let message = ''

  let log = ''
  let timer: ReturnType<typeof setInterval> | null = null

  let artwork: ArtworkView = placeholderArtwork('')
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
  $: gamePath = primary?.root ?? ''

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
    state.serverRun.mismatch ? state.serverRun.message : '',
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

  // ── 派生：快捷入口 ─────────────────────────────────────
  //
  // 只列后端真的支持、且当前可见的入口（§7「不支持的操作不显示」）。
  // 不把所有导航照搬一遍：这里只放高频的 5 个。
  type Quick = { id: string; label: string; sub: string; icon: string; run: () => void }

  $: quickAll = [
    {
      id: 'mods',
      label: '管理 MOD',
      sub: '启用 / 禁用注入',
      icon: 'mods',
      run: () => onNavigate('game', 'mods'),
    },
    {
      id: 'profiles',
      label: '配置档',
      sub: '切换存档快照',
      icon: 'profiles',
      run: () => onNavigate('game', 'profiles'),
    },
    {
      id: 'components',
      label: '管理组件',
      sub: '版本与来源',
      icon: 'components',
      run: () => onNavigate('global', 'components'),
    },
    {
      id: 'open-game',
      label: '打开游戏目录',
      sub: '资源管理器',
      icon: 'library',
      run: () => openFolder('game'),
    },
    {
      id: 'check-update',
      label: '检查更新',
      sub: '只比对不下载',
      icon: 'updates',
      run: () => checkUpdate(),
    },
  ] as Quick[]

  // 导航型入口要求目标路由可见；动作型入口只在有游戏时才有意义。
  // 「检查更新」查的是启动器自身，与有没有选游戏无关，所以始终显示。
  $: quickActions = quickAll
    .filter((q) => {
      if (q.id === 'open-game') return !!gameId
      if (q.id === 'check-update') return true
      return navIds.includes(q.id)
    })
    .slice(0, 5)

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

  /** 端口行：配置值与实际监听分开，不能因为配置里写了就显示正常。 */
  $: portRows = [
    {
      label: 'HTTP',
      cfg: state.ports.httpPort ? String(state.ports.httpPort) : '未配置',
      live: state.ports.httpOpen,
    },
    {
      label: 'UDP',
      cfg: state.ports.gamePort ? String(state.ports.gamePort) : '未配置',
      live: state.ports.gameOpen,
    },
  ]

  /**
   * 过滤无效时间戳。
   *
   * 后端 `CheckedAt` 是 Go 的 `time.Time`，从未检查过时是**零值**，
   * 序列化成 `0001-01-01T00:00:00Z` 而不是空串。直接展示会变成
   * "上次检查 0001-01-01 00:00"——把"从没检查过"说成一个具体日期，
   * 比不显示更糟。这里按零值前缀拦掉。
   */
  function validStamp(s: string): string {
    if (!s || s.startsWith('0001-01-01')) return ''
    return stamp(s)
  }

  $: checkedLabel = validStamp(state.update?.checkedAt ?? '')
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

    {#if gamePath}
      <p class="hero-path mono" title={gamePath}>{gamePath}</p>
    {/if}

    <div class="hero-actions">
      <button class="primary" on:click={startPrivate} disabled={!!busy || !gate.private}>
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
    {#if state.running.server && !canStopServer && !state.running.game}
      <p class="reason">服务端在运行但游戏未运行，可以停止。</p>
    {/if}
  </div>

  {#if gameId}
    <button
      class="cover-btn"
      aria-expanded={coverOpen}
      on:click={() => (coverOpen = !coverOpen)}
    >
      {coverOpen ? '收起封面设置' : '更换封面'}
    </button>
  {/if}
</section>

{#if coverOpen && gameId}
  <section class="cover-panel">
    <div class="cover-head">
      <span class="cover-title">封面素材</span>
      <span class="hint"
        >用于总览大图与游戏库卡片。内置图由程序生成，不随包分发第三方美术。</span
      >
    </div>
    <Artwork
      field={heroField}
      name={gameName}
      kind="thumb"
      gameId={gameId}
      editable
      on:updated={() => refreshArtwork(gameId)}
    />
  </section>
{/if}

{#if sessionActive}
  <div class="session-bar">
    <span class="dot" data-tone={tone} />
    <span class="session-mode">{modeText}</span>
    <span class="session-phase">{phaseText}</span>
    {#if state.running.sessionMsg}<span class="session-msg">{state.running.sessionMsg}</span>{/if}
    <span class="session-pid mono">PID {state.running.sessionPid}</span>
  </div>
{/if}

<div class="modes" role="note" aria-label="启动模式说明">
  <div class="mode-note" data-mode="official">
    <span class="mode-name">官方</span>
    <span class="mode-text">启动官方客户端，不接管私服网络。</span>
  </div>
  <div class="mode-note" data-mode="private">
    <span class="mode-name">私服</span>
    <span class="mode-text">启动服务端、本地代理与注入，共用同一份客户端。</span>
  </div>
</div>

{#if blockers.length}
  <div class="banner">
    <strong>启动前需要处理</strong>
    {#each blockers as b}<p>{b}</p>{/each}
  </div>
{/if}

{#if message}
  <div class="banner quiet-banner">{message}</div>
{/if}

<section class="section">
  <div class="section-head">
    <h2>环境概览</h2>
    {#if checkedLabel}
      <span class="section-meta mono">上次检查 {checkedLabel}</span>
    {:else}
      <span class="section-meta">尚未检查更新</span>
    {/if}
  </div>

  <div class="grid">
    <article class="panel">
      <div class="panel-title">
        <span>客户端</span>
        <span class="tag" data-tone={state.client.ready ? 'ok' : 'warn'}>
          {state.client.ready ? '就绪' : '需处理'}
        </span>
      </div>
      <div class="body">
        <div class="big mono">{state.client.version || '版本未知'}</div>
        <div class="path mono" title={state.client.path}>{state.client.path || '路径未配置'}</div>
        <div class="meta-row">
          <span class="muted">文件检查</span>
          <span>{state.client.ready ? '通过' : (state.client.note || '未通过')}</span>
        </div>
      </div>
    </article>

    <article class="panel">
      <div class="panel-title">
        <span>服务端</span>
        <span class="tag" data-tone={state.compatible && !state.serverRun.mismatch ? 'ok' : 'bad'}>
          {state.serverRun.mismatch ? '运行目标不一致' : state.compatible ? '版本一致' : '版本不一致'}
        </span>
      </div>
      <div class="body">
        <div class="big mono">{state.declared || '版本未知'}</div>
        <div class="path mono" title={state.server.path}>{state.server.path || '路径未配置'}</div>
        <div class="meta-row">
          <span class="muted">文件检查</span>
          <span>{state.server.ready ? '通过' : (state.server.note || '未通过')}</span>
        </div>
      </div>
    </article>

    <article class="panel">
      <div class="panel-title">
        <span>运行状态</span>
        <span class="tag" data-tone={state.running.game ? 'ok' : undefined}>
          {state.running.game ? '游戏运行中' : '空闲'}
        </span>
      </div>
      <div class="body">
        <div class="rows">
          <div class="row">
            <span class="muted">游戏进程</span>
            <span class="mono">{state.running.game ? `PID ${state.running.gamePid}` : '未运行'}</span>
          </div>
          <div class="row">
            <span class="muted">服务端进程</span>
            <span class="mono">{state.running.server ? `PID ${state.running.srvPid}` : '未运行'}</span>
          </div>
          {#each portRows as p (p.label)}
            <div class="row">
              <span class="muted">{p.label} 端口</span>
              <span class="mono">
                {p.cfg}
                <span class="live" data-on={p.live}>{p.live ? '监听中' : '未监听'}</span>
              </span>
            </div>
          {/each}
        </div>
        {#if state.ports.mismatch && state.ports.mismatchMsg}
          <p class="warn-note">{state.ports.mismatchMsg}</p>
        {/if}
      </div>
    </article>
  </div>
</section>

<section class="two-col">
  <article class="panel">
    <div class="panel-title">
      <span>快捷操作</span>
    </div>
    <div class="body">
      {#if quickActions.length === 0}
        <p class="hint">当前游戏没有可用的快捷入口。</p>
      {:else}
        <div class="quick-grid">
          {#each quickActions as q (q.id)}
            <button
              class="quick-tile"
              aria-label={q.label}
              on:click={q.run}
              disabled={!!busy}
            >
              <NavIcon name={q.icon} size={18} />
              <span class="quick-label">{q.label}</span>
              <span class="quick-sub">{q.sub}</span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
  </article>

  <article class="panel">
    <div class="panel-title">
      <span>最近活动</span>
      <button class="link" on:click={() => onNavigate('global', 'activity')}>查看全部</button>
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
          {#each activity.value.slice(0, 6) as entry (entry.id)}
            <li class="activity-row">
              <span class="dot" data-tone={entry.result === 'failed' ? 'bad' : 'ok'} />
              <span class="activity-body">
                <span class="activity-detail">{entry.detail || entry.kindLabel || entry.kind}</span>
                <span class="activity-sub">{entry.kindLabel || entry.kind}</span>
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

<section class="panel log-panel">
  <div class="panel-title">
    <span>会话日志</span>
    <span class="log-head-right">
      <span class="dim mono">%AppData%\SilverWolfLauncher\logs</span>
      <button class="link" on:click={() => openFolder('logs')} disabled={!!busy}>
        打开日志目录
      </button>
    </span>
  </div>
  <pre class="log">{log || '暂无会话日志。启动一次私服后这里会出现完整记录。'}</pre>
</section>

<style>
  /* ── Hero ───────────────────────────────────────────────
     大图 + 双向遮罩。遮罩不是装饰：它让白字在任何素材上都可读，
     属于设计系统允许的例外（"Hero 上的可读性遮罩不算渐变堆砌"）。
     方向跟着文字走：文字在左，左侧就必须更深，否则标题压到亮部就糊了。 */
  .hero {
    position: relative;
    display: flex;
    align-items: flex-end;
    min-height: 320px;
    height: clamp(300px, 30vh, 340px);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-hero);
    overflow: hidden;
    background: var(--color-base-bg);
  }

  .hero-art {
    position: absolute;
    inset: 0;
  }

  /* 左侧为主可读区，底部保证按钮压得住；右侧保持图片通透 */
  .hero-veil {
    position: absolute;
    inset: 0;
    background:
      linear-gradient(to right, var(--color-app-bg) 0%, transparent 64%),
      linear-gradient(to top, var(--color-app-bg) 0%, transparent 46%);
  }

  .hero-body {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    width: 100%;
    /* 文字只占左侧，右侧留给主视觉（任务书 §4.1：人物不被文字遮挡） */
    max-width: min(620px, 60%);
    padding: var(--space-8);
    padding-right: var(--space-4);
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

  .hero-path {
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .hero-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-top: var(--space-2);
  }

  .reason {
    font-size: var(--text-sm);
    color: var(--color-warning);
    max-width: 46ch;
  }

  /* 封面入口：Hero 右上角，克制的小按钮，不抢启动按钮的注意力 */
  .cover-btn {
    position: absolute;
    top: var(--space-4);
    right: var(--space-4);
    height: 30px;
    padding: 0 var(--space-3);
    border: 1px solid var(--color-border-strong);
    border-radius: var(--radius-control);
    background: var(--color-scrim);
    color: var(--color-text-secondary);
    font-size: var(--text-sm);
    backdrop-filter: none;
  }
  .cover-btn:hover {
    border-color: var(--color-border-brand);
    color: var(--color-text);
  }

  .cover-panel {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    padding: var(--space-4);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-card);
    background: var(--color-base-bg);
  }
  .cover-head { display: flex; align-items: baseline; gap: var(--space-3); flex-wrap: wrap; }
  .cover-title { font-size: var(--text-md); font-weight: var(--weight-medium); }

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

  /* ── 模式说明（任务书 §5：不要一行细小灰字）───────────────
     两块并排，各自有标签与一句解释。左边线用语义色区分官方/私服，
     但不靠颜色单独表意——标签文字本身就是区分。 */
  .modes {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--layout-card-gap);
  }

  .mode-note {
    display: flex;
    align-items: baseline;
    gap: var(--space-3);
    padding: var(--space-3) var(--space-4);
    border: 1px solid var(--color-border);
    border-left: 2px solid var(--color-border-strong);
    border-radius: var(--radius-control);
    background: var(--color-base-bg);
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
  }
  .mode-note[data-mode='private'] { border-left-color: var(--color-brand); }
  .mode-name {
    flex: none;
    color: var(--color-text);
    font-weight: var(--weight-medium);
  }
  .mode-text { line-height: var(--leading-normal); }

  .banner {
    padding: var(--space-3) var(--space-4);
    border: 1px solid var(--color-warning-border);
    border-radius: var(--radius-card);
    background: var(--color-warning-soft);
    color: var(--color-warning);
    font-size: var(--text-sm);
  }
  .banner p { margin-top: var(--space-1); color: var(--color-warning); white-space: pre-wrap; }
  .banner.quiet-banner {
    border-color: var(--color-border);
    background: var(--color-base-bg);
    color: var(--color-text-secondary);
    white-space: pre-wrap;
  }

  /* ── 区块标题 ─────────────────────────────────────────── */
  .section { display: flex; flex-direction: column; gap: var(--space-3); }
  .section-head { display: flex; align-items: baseline; justify-content: space-between; gap: var(--space-4); }
  .section-head h2 { font-size: var(--text-lg); font-weight: var(--weight-semibold); }
  .section-meta { font-size: var(--text-xs); color: var(--color-text-muted); }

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

  .meta-row {
    display: flex;
    justify-content: space-between;
    gap: var(--space-3);
    margin-top: var(--space-3);
    padding-top: var(--space-3);
    border-top: 1px solid var(--color-border);
    font-size: var(--text-sm);
  }

  .rows { display: flex; flex-direction: column; gap: var(--space-2); font-size: var(--text-base); }
  .row { display: flex; justify-content: space-between; align-items: baseline; gap: var(--space-3); }

  /* 监听状态：颜色 + 文字双通道，不只靠颜色 */
  .live {
    margin-left: var(--space-2);
    font-size: var(--text-xs);
    color: var(--color-text-muted);
  }
  .live[data-on='true'] { color: var(--color-success); }

  .warn-note {
    margin-top: var(--space-3);
    font-size: var(--text-xs);
    color: var(--color-warning);
    line-height: var(--leading-normal);
  }

  /* ── 快捷操作 + 最近活动（两列，§9）──────────────────── */
  .two-col {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: var(--layout-card-gap);
    align-items: start;
  }

  /* 固定 3 列，不用 auto-fill：auto-fill 在这个宽度下会排成 4+1，
     落单的最后一个很难看，而且列数随窗口宽度跳变。3 列时 5 个入口是
     3+2，第二行左对齐——这是网格的正常行为，不是缺陷。 */
  .quick-grid {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--space-2);
  }

  .quick-tile {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    padding: var(--space-3);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-control);
    background: var(--color-base-bg);
    color: var(--color-text-secondary);
    text-align: left;
    transition:
      background var(--duration) var(--ease),
      border-color var(--duration) var(--ease),
      color var(--duration) var(--ease);
  }
  .quick-tile:hover:not(:disabled) {
    border-color: var(--color-border-brand);
    background: var(--color-surface-hover);
    color: var(--color-text);
  }
  .quick-tile:disabled { opacity: 0.55; }
  .quick-label { font-size: var(--text-base); color: var(--color-text); }
  .quick-tile:hover:not(:disabled) .quick-label { color: var(--color-text); }
  .quick-sub { font-size: var(--text-xs); color: var(--color-text-muted); }

  .link {
    background: none;
    border: none;
    padding: 0;
    font-size: var(--text-sm);
    color: var(--color-brand);
    text-align: right;
  }
  .link:hover { color: var(--color-brand-hover); }

  .hint {
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    line-height: var(--leading-normal);
  }

  /* ── 最近活动 ─────────────────────────────────────────── */
  .activity { display: flex; flex-direction: column; margin: 0; padding: 0; list-style: none; }

  .activity-row {
    display: flex;
    align-items: flex-start;
    gap: var(--space-3);
    padding: var(--space-2) 0;
    border-bottom: 1px solid var(--color-border);
    font-size: var(--text-sm);
  }
  .activity-row:last-child { border-bottom: none; }
  .activity-row:first-child { padding-top: 0; }
  .activity-row .dot { margin-top: 6px; }

  .activity-body { display: flex; flex-direction: column; gap: 2px; flex: 1; min-width: 0; }
  .activity-detail {
    color: var(--color-text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .activity-sub { font-size: var(--text-xs); color: var(--color-text-muted); }
  .activity-time {
    flex: none;
    color: var(--color-text-muted);
    font-size: var(--text-xs);
    white-space: nowrap;
  }

  /* ── 会话日志 ─────────────────────────────────────────── */
  .log-panel { display: flex; flex-direction: column; min-height: 0; }
  .log-head-right { display: flex; align-items: center; gap: var(--space-4); flex-wrap: wrap; }
  pre.log { max-height: 220px; min-height: 120px; }

  /* ── 响应式 ───────────────────────────────────────────────
     断点按内容宽度定，不按窗口宽度猜：
     1168 逻辑宽（150% 缩放的常见窗口）必须保持三列，否则环境概览会
     在看起来"很宽"的窗口里突然掉成两列——实测就是这么发生的。 */
  @media (max-width: 1060px) {
    .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .two-col { grid-template-columns: minmax(0, 1fr); }
    .modes { grid-template-columns: minmax(0, 1fr); }
    .quick-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .hero-body { max-width: 70%; padding: var(--space-6); }
    h1 { font-size: var(--text-2xl); }
  }

  @media (max-width: 860px) {
    .grid { grid-template-columns: minmax(0, 1fr); }
    .hero {
      height: auto;
      min-height: 260px;
    }
    .hero-body { max-width: 100%; }
    .cover-btn { top: var(--space-3); right: var(--space-3); }
  }

  @media (prefers-reduced-motion: reduce) {
    .hero-actions button,
    .quick-tile { transition: none; }
  }
</style>
