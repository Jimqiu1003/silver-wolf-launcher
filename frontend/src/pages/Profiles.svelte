<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText } from '../lib/api'
  import { parseProfiles, profileLabel, type ProfilesView } from '../lib/profiles'
  import StateBlock from '../components/StateBlock.svelte'

  // 配置档（P4）。
  //
  // 一个配置档 = 一份游戏配置快照。用户可建多个、激活其中一个、删除。
  // 后端在 0.9.0 就有 Profile 能力（internal/app/profiles.go），P4 才接前端。
  //
  // 四态纪律（本项目返工过多次的地方）：
  //   · 外层 Field 说明"列表读没读到"——unavailable/error/unknown 都不能渲染成空列表；
  //   · 内层 active 说明"有没有激活的配置"——value 为 null 是正常状态，要给提示语，
  //     不能渲染成一行空白的条目；
  //   · 归一由 parseProfiles 负责（把 Go 零值折成 null），本页只按 state 分支。
  // 验收依据：docs/0.9.5-UI-INFORMATION-ARCHITECTURE.md §4

  /** null = 还没读到（首屏或调用抛错）。 */
  export let blocked = ''
  export let onRefresh: () => Promise<void> = async () => {}
  let pending = ''
  let view: ProfilesView | null = null
  let loading = true
  /** 调用本身抛错（绑定缺失、IPC 断链）时的文字，与后端给的 error 态分开记。 */
  let loadError = ''

  let name = ''
  let busy = false
  /** 后端返回的人类可读结果 / 异常文字，原样展示。 */
  let actionMessage = ''
  let actionFailed = false
  /** 两步删除：非空表示该行处于确认态，还没真正调用删除。 */
  let confirmId = ''

  // ── 数据 ───────────────────────────────────────────────
  async function load() {
    // 动作后刷新不再切回加载态：列表短暂消失比旧数据多留半秒更糟
    if (!view) loading = true
    try {
      view = parseProfiles(await api.profiles())
      loadError = ''
    } catch (e) {
      // 调不通同样是"读不到"，交给 error 态渲染，不是空列表
      view = null
      loadError = errText(e)
    } finally {
      loading = false
    }
  }

  onMount(() => {
    void load()
  })

  // ── 派生 ───────────────────────────────────────────────
  // ProfilesView 是 Field<ProfilesData | null>：state 为 ok 也不代表有数据，
  // 所以这里再判一次 value。少了这一层，将来后端返回 ok+null 就会被渲染成空列表。
  $: data = view?.state === 'ok' ? view.value : null
  $: hasData = data !== null
  $: entries = data?.profiles ?? []
  $: active = data?.active ?? null
  // active 是 Field：只有 ok 才有 id 可用，其余状态按"当前激活未知/没有"处理
  $: activeId = active?.state === 'ok' && active.value ? active.value.id : ''

  /** 创建时间只留到分钟：带 T 和时区的原样字符串在列表里不好读。 */
  function stamp(s: string): string {
    if (!s) return ''
    const t = s.replace('T', ' ')
    return t.length > 16 ? t.slice(0, 16) : t
  }

  type Row = { snapshot: typeof entries[number]['snapshot']; id: string; label: string; isActive: boolean; createdLabel: string }

  $: rows = entries.map(
    (p): Row => ({
      id: p.id, snapshot: p.snapshot,
      label: profileLabel(p),
      // 列表里的 isActive 与 active 字段理论上一致，任一为真都算使用中
      isActive: p.isActive || (activeId !== '' && p.id === activeId),
      createdLabel: stamp(p.createdAt),
    }),
  )

  $: canCreate = !busy && !blocked && name.trim() !== ''
  // 列表读不出来时不提供新建：创建结果没法核对，用户会以为建失败了
  $: showForm = !loading && !loadError && hasData

  // ── 动作 ───────────────────────────────────────────────
  // 所有绑定都返回 string：成功是提示，失败也可能是 string，异常才是 throw。
  // 两者都往同一个位置写，用户看到的是后端原话。
  async function run(fn: () => Promise<string>): Promise<boolean> {
    if (busy) return false
    busy = true
    actionFailed = false
    actionMessage = '正在处理…'
    try {
      actionMessage = (await fn()) || '完成'
      return true
    } catch (e) {
      actionFailed = true
      actionMessage = errText(e)
      return false
    } finally {
      busy = false
      await load()
    }
  }

  async function create() {
    const n = name.trim()
    if (!n || busy || blocked) return
    // 失败时保留输入，用户不用重打一遍
    if (await run(async () => {
      const result = await api.createProfile(n)
      return result.startsWith('hsr:profile:') ? '已保存「' + n + '」的启动配置' : result
    })) name = ''
  }

  async function activate(id: string) {
    if (blocked) return
    if (await run(() => api.activateProfile(id))) {
      pending = ''
      await onRefresh()
    }
  }

  async function remove(id: string) {
    if (busy) return
    const ok = await run(() => api.deleteProfile(id))
    if (ok) confirmId = ''
  }

  function onNameKey(e: KeyboardEvent) {
    if (e.key === 'Enter' && canCreate) void create()
  }
</script>

<header class="head">
  <h1>配置档</h1>
  <p class="muted sub">
    保存当前路径、端口和客户端版本。开启 MOD 时同时记录各目录的启用状态。配置档不复制游戏文件或存档。
  </p>
</header>

{#if blocked}<p class="notice" role="status">{blocked}</p>{/if}
{#if showForm}
  <section class="create">
    <label class="label" for="profile-name">新建配置档</label>
    <div class="create-row">
      <input
        id="profile-name"
        type="text"
        bind:value={name}
        placeholder="例如：4.7 原版 / 4.7 外观包"
        disabled={busy}
        on:keydown={onNameKey}
      />
      <button class="primary" on:click={create} disabled={!canCreate}>
        {busy ? '处理中…' : '新建配置'}
      </button>
    </div>
    <p class="hint">先调整游戏设置和 MOD，再新建快照。切换前可另存当前环境，以便恢复。</p>
  </section>
{/if}

{#if actionMessage}
  <p class="action" class:bad={actionFailed} role="status">{actionMessage}</p>
{/if}

{#if loading}
  <StateBlock state="loading" title="正在读取配置档" />
{:else if loadError}
  <StateBlock state="error" title="读取配置档失败" message={loadError} />
{:else if view?.state === 'unavailable'}
  <!-- 游戏不支持 Profile：这是"没有这个能力"，不是"你还没建过" -->
  <StateBlock
    state="unavailable"
    title="这个游戏不支持配置档"
    message={view?.message || '该游戏的适配器没有声明 profile 能力。'}
  />
{:else if view?.state === 'error'}
  <StateBlock state="error" title="读取配置档失败" message={view?.message ?? ''} />
{:else if !view || view.state === 'unknown'}
  <StateBlock
    state="unknown"
    title="配置档状态未知"
    message={view?.message || '后端没有返回可辨识的状态，无法判断是读不到还是确实为空。'}
  />
{:else if !hasData}
  <!-- 状态是 ok 却没有数据：仍然不能当成"你还没有配置档" -->
  <StateBlock
    state="unknown"
    title="配置档数据缺失"
    message={view?.message || '后端返回了成功状态，但没有配置档数据。'}
  />
{:else if rows.length === 0}
  <StateBlock
    state="empty"
    title="还没有配置档"
    message="新建一个配置档后，它会出现在这里；激活后启动游戏就会使用它。"
  />
{:else}
  {#if active && active.state !== 'ok'}
    <!-- active 层单独判：列表读到了，但"当前用哪个"仍是未知或没有 -->
    <p class="notice" data-tone={active.state === 'error' ? 'bad' : 'warn'}>
      {#if active.state === 'error'}
        读取当前激活的配置失败：{active.message ?? '原因未知'}
      {:else if active.state === 'unavailable'}
        {active.message || '没有激活的配置档'}
      {:else}
        当前激活状态未知{active.message ? `：${active.message}` : ''}
      {/if}
    </p>
  {/if}

  <ul class="list" aria-label="配置档列表">
    {#each rows as r (r.id)}
      <li class="row" class:current={r.isActive}>
        <div class="ident">
          <span class="name">{r.label}</span>
          {#if r.isActive}<span class="tag" data-tone="brand">{r.snapshot === null ? '旧标记' : r.snapshot?.changed ? '已偏离快照' : '使用中'}</span>{/if}
        </div>

        <p class="created mono">{r.createdLabel ? `创建于 ${r.createdLabel}` : '创建时间未记录'}</p>

        <div class="actions">
          {#if (!r.isActive || r.snapshot?.changed) && r.snapshot !== null}
            {#if r.snapshot}
              <button disabled={busy || !!blocked} on:click={() => { pending = r.id; confirmId = '' }}>{r.isActive ? '恢复快照' : '切换配置'}</button>
            {:else}
            <button
              class="quiet"
              aria-label={`激活 ${r.label}`}
              on:click={() => activate(r.id)}
              disabled={busy}
            >
              激活
            </button>
            {/if}
          {/if}

          {#if confirmId === r.id}
            {#if r.isActive}
              <span class="warn">这是正在使用的配置档，请先激活其他配置档再删除。</span>
            {/if}
            <button aria-label={`确认删除 ${r.label}`} on:click={() => remove(r.id)} disabled={busy || r.isActive}>
              确认删除
            </button>
            <button class="quiet" aria-label={`取消删除 ${r.label}`} on:click={() => (confirmId = '')}>
              取消
            </button>
          {:else}
            <button
              class="quiet"
              aria-label={`删除 ${r.label}`}
              on:click={() => { confirmId = r.id; pending = '' }}
              disabled={busy}
            >
              删除
            </button>
          {/if}
        </div>
        {#if r.snapshot}
          <div class="summary">
            <span>{r.snapshot.version || '版本未知'}</span>
            <span>{r.snapshot.server.split(/[\\/]/).pop() || '未选服务端'}</span>
            <span>{r.snapshot.mods ? 'MOD ' + (r.snapshot.enabled?.length ?? 0) + ' / ' + r.snapshot.total : 'MOD 已关闭'}</span>
          </div>
          <details open={pending === r.id}>
            <summary>查看环境</summary>
            <p>客户端 · {r.snapshot.client || '未设置'}</p>
            <p>服务端 · {r.snapshot.server || '未设置'}</p>
            {#if r.snapshot.mods}<p>已启用 · {r.snapshot.enabled?.join('、') || '无'}</p>{/if}
          </details>
          {#if pending === r.id}
            <div class="apply">
              <span>将替换已保存设置{r.snapshot.mods ? '，并按快照重命名 MOD 目录以恢复开关' : ''}。</span>
              <button class="primary" disabled={busy || !!blocked} on:click={() => activate(r.id)}>确认应用</button>
              <button disabled={busy} on:click={() => (pending = '')}>取消</button>
            </div>
          {/if}
        {:else if r.snapshot === null}
          <p class="summary">旧版仅保存了名称，请从当前设置新建快照。</p>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  .summary, details, .apply { grid-column:1 / -1; overflow-wrap:anywhere; font-size:13px; color:var(--muted); }
  .summary, .apply { display:flex; align-items:center; flex-wrap:wrap; gap:12px; }
  .summary span { padding:4px 9px; border-radius:6px; background:var(--panel); border:1px solid var(--line); }
  summary { cursor:pointer; }
  details p { margin-top:6px; }
  .apply { padding:12px 0; }
  /* 排版建立层级：标题 → 说明 → 表单 → 结果 → 列表。
     没有卡片墙，列表是一整块分隔线结构。 */
  .head { display: flex; flex-direction: column; gap: var(--space-2); }
  h1 {
    font-size: var(--text-2xl);
    font-weight: var(--weight-semibold);
    letter-spacing: 0.01em;
  }
  .sub { font-size: var(--text-base); max-width: 62ch; }

  /* ── 新建 ─────────────────────────────────────────────── */
  .create {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .label {
    font-size: var(--text-sm);
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--color-text-muted);
  }
  .create-row {
    display: flex;
    gap: var(--space-2);
    align-items: center;
  }
  .create-row input { flex: 1 1 auto; min-width: 0; max-width: 420px; }
  .create-row button { flex: none; }
  .hint {
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    line-height: var(--leading-normal);
  }

  /* ── 动作结果 ─────────────────────────────────────────── */
  .action {
    padding: var(--space-3) var(--space-4);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-card);
    background: var(--color-base-bg);
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
    white-space: pre-wrap;
    word-break: break-word;
  }
  .action.bad {
    border-color: var(--color-danger-border);
    background: var(--color-danger-soft);
    color: var(--color-danger);
  }

  /* ── 激活状态提示 ─────────────────────────────────────── */
  .notice {
    padding: var(--space-2) var(--space-3);
    border-left: 2px solid var(--color-warning-border);
    font-size: var(--text-sm);
    color: var(--color-warning);
  }
  .notice[data-tone='bad'] { border-left-color: var(--color-danger-border); color: var(--color-danger); }

  /* ── 列表 ─────────────────────────────────────────────── */
  .list {
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-card);
    background: var(--color-base-bg);
  }

  .row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 200px) auto;
    align-items: center;
    gap: var(--space-2) var(--space-4);
    padding: 14px var(--space-4);
    border-bottom: 1px solid var(--color-border);
  }
  .row:last-child { border-bottom: none; }

  .ident {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-md);
    font-weight: var(--weight-medium);
    color: var(--color-text);
  }
  /* 使用中只改文字色与标签，不加发光、不加位移 */
  .row.current .name { color: var(--color-brand); }
  .ident .tag { height: 20px; }

  .created {
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .actions {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: var(--space-2);
  }
  .actions button { padding: 5px 12px; font-size: var(--text-sm); }

  .warn {
    font-size: var(--text-xs);
    color: var(--color-warning);
    max-width: 32ch;
    line-height: var(--leading-normal);
  }

  @media (max-width: 900px) {
    .row {
      grid-template-columns: minmax(0, 1fr);
      align-items: start;
    }
    .actions { justify-content: flex-start; }
  }

  @media (prefers-reduced-motion: reduce) {
    .row, .actions button { transition: none; }
  }
</style>
