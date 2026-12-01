<script lang="ts">
  // 顶栏：当前页面标题 + 右侧插槽（通知、搜索）。
  //
  // 刻意只放"这是哪一页"和"全局动作"，不放页面级操作按钮：
  // 页面自己的主操作属于页面内容区，混进顶栏后每加一页都要动外壳。
  export let title = ''
  export let subtitle = ''
</script>

<header class="topbar">
  <div class="titles">
    <!-- 用 p 而不是 h1：现有 5 个页面各自已经有 <h1>，
         顶栏再放一个 h1 就会出现两个同名标题，读屏会念两遍。
         页面自己拥有标题层级，顶栏只是"你现在在哪"的指示。 -->
    <p class="title">{title}</p>
    {#if subtitle}
      <p class="subtitle">{subtitle}</p>
    {/if}
  </div>
  <div class="right">
    <slot name="right" />
  </div>
</header>

<style>
  .topbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
    flex: none;
    height: var(--layout-topbar-h);
    padding: 0 var(--layout-pad-x);
    border-bottom: 1px solid var(--color-border);
    background: var(--color-app-bg);
  }

  .titles {
    display: flex;
    align-items: baseline;
    gap: var(--space-3);
    min-width: 0;
  }

  .title {
    font-size: var(--text-md);
    font-weight: var(--weight-medium);
    letter-spacing: 0.01em;
    color: var(--color-text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .subtitle {
    font-size: var(--text-sm);
    color: var(--color-text-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .right {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex: none;
  }

  @media (max-width: 1180px) {
    .topbar { padding: 0 var(--space-5); }
  }
</style>
