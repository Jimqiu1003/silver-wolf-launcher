<script lang="ts">
  export let total: number
  export let enabled: number
</script>

<div class="stats" role="group" aria-label="MOD 统计" title="按本地目录统计，游戏内加载情况请在游戏中确认">
  <span>总数 <b>{total}</b></span>
  <span>已启用 <b>{enabled}</b></span>
  <span>已禁用 <b>{total - enabled}</b></span>
</div>

<style>
  .stats {
    display: flex;
    flex-wrap: wrap;
    column-gap: var(--space-3);
    font-size: var(--text-sm);
    color: var(--color-text-muted);
    font-variant-numeric: tabular-nums;
  }
  b { color: var(--color-text); font-weight: var(--weight-medium); margin-inline-start: 2px; }
</style>
