<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText } from '../lib/api'
  import type { Field } from '../lib/view'
  import type { PackageView } from '../lib/view'
  import { parsePackages, verdictLabel, verdictTone } from './packages-data'
  import StateBlock from '../components/StateBlock.svelte'
  import type { BlockState } from '../components/state-block'
  import { fromFieldState } from '../components/state-block'

  // 包页（P4）。
  //
  // 与「组件」页的区别：组件看实况（装没装、路径在不在），
  // 包看版本决策（本地 vs 上游最新，用户跳过过没有）。
  // 判定全部在后端 internal/packages.Evaluate，这里只翻译与排版。
  //
  // 四态纪律：按 state 分支；unavailable / unknown / error 都**不能**渲染成空列表。
  // 尤其 skipped：它是用户主动跳过，不是错误，不能套用错误态的红框与"处理"按钮。

  let view: Field<PackageView[]> = { state: 'unknown', value: [], message: '正在读取包状态…' }
  let loaded = false
  let loading = false

  async function load() {
    loading = true
    try {
      view = parsePackages(await api.packages())
    } catch (e) {
      view = { state: 'error', value: [], message: errText(e) }
    } finally {
      loading = false
      loaded = true
    }
  }

  onMount(load)

  /** 没有跳过记录时不显示那一栏（否则每行都是空占位，反而看不清重点）。 */
  $: anySkipped = view.state === 'ok' && view.value.some((p) => !!p.skipped)

  function blockState(): BlockState {
    if (view.state === 'ok') return fromFieldState('ok', view.value.length === 0)
    return fromFieldState(view.state)
  }

  $: stateBlock = blockState()
</script>

<header class="head">
  <div>
    <h1>包</h1>
    <p class="muted sub">
      XXMI 里登记的各个包：本地装的是哪一版、上游最新是哪一版、你有没有跳过某一版。
    </p>
  </div>
  <button class="quiet" on:click={load} disabled={loading} aria-busy={loading}>
    {loading ? '读取中…' : '刷新'}
  </button>
</header>

{#if !loaded}
  <StateBlock state="loading" title="正在读取包状态" />
{:else}
  {#if view.state === 'ok' && view.value.length > 0}
    <section class="panel">
      <div class="panel-title">
        版本
        <span class="count">{view.value.length} 项</span>
      </div>
      <div class="rows">
        <div class="row head-row" aria-hidden="true">
          <span class="label">包</span>
          <span class="label">结论</span>
          <span class="label">本地</span>
          <span class="label">上游最新</span>
          {#if anySkipped}<span class="label">已跳过</span>{/if}
        </div>
        {#each view.value as p (p.key)}
          <article class="row" data-verdict={p.verdict} data-prompt={p.prompt ? 'true' : 'false'}>
            <div class="cell name">
              <span class="pkg">{p.name}</span>
              {#if p.prompt}
                <span class="hint">建议更新</span>
              {/if}
            </div>

            <div class="cell">
              <span class="verdict" data-tone={verdictTone(p.verdict)}>{verdictLabel(p.verdict)}</span>
              {#if p.verdict === 'skipped'}
                <!-- 用户自己的决定：说明白它是"已生效的偏好"，不是待修的错误 -->
                <span class="note">这个版本不会再提示；装了新版本后自动回到常规判定。</span>
              {/if}
              {#if p.message}
                <span class="note msg" data-role="message">{p.message}</span>
              {/if}
            </div>

            <div class="cell">
              <span class="mono">{p.deployed || '—'}</span>
            </div>

            <div class="cell">
              {#if p.latest}
                <span class="mono">{p.latest}</span>
              {:else}
                <span class="dim">未获取</span>
              {/if}
            </div>

            {#if anySkipped}
              <div class="cell">
                {#if p.skipped}
                  <span class="mono">{p.skipped}</span>
                {:else}
                  <span class="dim">—</span>
                {/if}
              </div>
            {/if}
          </article>
        {/each}
      </div>
    </section>
  {:else}
    <!-- 空、不可用、读不到、出错各自措辞不同，绝不混成"没有包" -->
    <StateBlock
      state={stateBlock}
      title={view.state === 'unavailable'
        ? '包信息当前不可用'
        : view.state === 'error'
          ? '读取包状态失败'
          : view.state === 'unknown'
            ? '包状态未初始化'
            : '没有可展示的包'}
      message={view.message}
      actionLabel="重新读取"
      onAction={load}
    />
  {/if}
{/if}

<p class="foot">
  版本判定在后端完成（internal/packages），界面不自行比较版本号。
</p>

<style>
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 24px;
    margin-bottom: 24px;
  }
  h1 { font-size: 26px; font-weight: 600; }
  .sub { margin-top: 5px; font-size: 13px; }

  .count { margin-left: 8px; font-size: 11.5px; font-weight: 400; color: var(--color-text-muted); }

  .rows { display: flex; flex-direction: column; }
  /* 表头只出现一次：每一行重复一遍列名等于把 chrome 当地址用 */
  .head-row {
    padding-top: 10px;
    padding-bottom: 8px;
    border-bottom: 1px solid var(--color-border);
  }
  .row {
    display: grid;
    grid-template-columns: minmax(160px, 1fr) minmax(240px, 2fr) auto auto auto;
    gap: 16px;
    align-items: start;
    padding: 12px 16px;
    border-bottom: 1px solid var(--color-border);
  }
  .row:last-child { border-bottom: none; }

  /* 建议更新的行给一条左侧强调线：不靠整块高饱和背景抢注意力 */
  .row[data-prompt='true'] {
    box-shadow: inset 2px 0 0 var(--color-brand);
    background: var(--color-brand-softer);
  }

  .cell { display: flex; flex-direction: column; gap: 3px; min-width: 0; font-size: 13px; }
  .label { font-size: 11px; color: var(--color-text-muted); }
  .pkg { color: var(--color-text); }

  .hint {
    align-self: flex-start;
    margin-top: 2px;
    padding: 1px 8px;
    border-radius: var(--radius-pill);
    border: 1px solid var(--color-border-brand);
    background: var(--color-brand-soft);
    color: var(--color-brand);
    font-size: 11px;
  }

  .verdict {
    align-self: flex-start;
    padding: 1px 8px;
    border-radius: var(--radius-pill);
    border: 1px solid var(--color-border-strong);
    font-size: 11.5px;
    color: var(--color-text-secondary);
  }
  .verdict[data-tone='ok'] {
    border-color: var(--color-success-border);
    background: var(--color-success-soft);
    color: var(--color-success);
  }
  .verdict[data-tone='warn'] {
    border-color: var(--color-warning-border);
    background: var(--color-warning-soft);
    color: var(--color-warning);
  }
  .verdict[data-tone='bad'] {
    border-color: var(--color-danger-border);
    background: var(--color-danger-soft);
    color: var(--color-danger);
  }
  /* skipped 用中性灰：它不是错误，只是用户的选择 */
  .verdict[data-tone='muted'] {
    border-color: var(--color-border-strong);
    color: var(--color-text-muted);
  }

  .note { font-size: 11.5px; color: var(--color-text-muted); line-height: 1.5; }
  .note.msg { color: var(--color-text-secondary); }

  .foot { margin-top: 16px; font-size: 12px; color: var(--color-text-muted); }
</style>
