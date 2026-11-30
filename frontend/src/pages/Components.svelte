<script lang="ts">
  import type { State } from '../lib/types'

  export let state: State

  const kindLabel: Record<string, string> = {
    self: '本程序',
    external: '外部',
    generated: '生成物',
  }

  const statusLabel: Record<string, string> = {
    ok: '正常',
    warning: '需注意',
    missing: '缺失',
  }

  function tone(status: string): string {
    if (status === 'ok') return 'ok'
    if (status === 'warning') return 'warn'
    return 'bad'
  }

  $: rows = state.components ?? []
</script>

<header class="head">
  <div>
    <h1>组件</h1>
    <p class="muted sub">
      启动器由哪些东西组成、各自本地是什么版本。外部程序只做登记，不代为下载。
    </p>
  </div>
</header>

<section class="panel">
  <div class="panel-title">
    登记表
    <span class="dim mono">internal/components/components.json</span>
  </div>
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>组件</th>
          <th>类型</th>
          <th>本地版本</th>
          <th>状态</th>
          <th>来源</th>
        </tr>
      </thead>
      <tbody>
        {#each rows as r}
          <tr>
            <td>
              <div class="name">{r.name}</div>
              {#if r.note}<div class="note">{r.note}</div>{/if}
            </td>
            <td class="mono dim">{kindLabel[r.kind] ?? r.kind}</td>
            <td class="mono ver">{r.localVersion || '—'}</td>
            <td>
              <span class="tag" data-tone={tone(r.status)}>{statusLabel[r.status] ?? r.status}</span>
              {#if r.message}<div class="note msg">{r.message}</div>{/if}
            </td>
            <td class="mono dim src" title={r.localPath || r.source}>{r.source}</td>
          </tr>
        {/each}
        {#if rows.length === 0}
          <tr><td colspan="5" class="empty">没有读到组件登记表。</td></tr>
        {/if}
      </tbody>
    </table>
  </div>
</section>

<p class="foot">
  上游最新版本的比对属于下一步（自更新检测）。现在这一页只反映本地真实状态。
</p>

<style>
  .head { margin-bottom: 24px; }
  h1 { font-size: 26px; font-weight: 600; }
  .sub { margin-top: 5px; font-size: 13px; }

  .table-wrap { overflow: auto; }
  table { width: 100%; border-collapse: collapse; font-size: 13px; }
  th {
    text-align: left;
    font-weight: 500;
    color: var(--dim);
    padding: 9px 16px;
    border-bottom: 1px solid var(--line);
    white-space: nowrap;
  }
  td { padding: 11px 16px; border-bottom: 1px solid var(--line-soft); vertical-align: top; }
  tr:last-child td { border-bottom: none; }

  .name { color: var(--text); }
  .note { margin-top: 3px; font-size: 11.5px; color: var(--dim); line-height: 1.5; }
  .msg { color: var(--warn); }
  .ver { font-size: 12px; word-break: break-all; max-width: 260px; }
  .src { max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  td.mono.dim { white-space: nowrap; }
  .empty { color: var(--dim); text-align: center; padding: 26px; }

  .foot { margin-top: 16px; font-size: 12px; color: var(--dim); }
</style>

